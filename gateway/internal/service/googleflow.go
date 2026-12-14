package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"github.com/yypyyd/infinite-canvas/gateway/internal/netguard"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/googleflow"
	"gorm.io/gorm"
)

func flowOnline(t model.TokenAccount, now time.Time) bool {
	seen, ok := jsonMapInt(t.Meta, "flow_seen")
	return ok && now.Sub(time.Unix(int64(seen), 0)) < googleflow.WorkerTTL
}

// A connected admin browser reports the signed-in email and its displayed
// balance. Connection IDs are scheduling leases, not authentication.
func (s *V1Service) PollFlow(ctx context.Context, w googleflow.Worker) (*model.FlowJob, error) {
	if uuid.Validate(w.ID) != nil || len(w.ID) != 36 {
		return nil, googleflow.ErrInvalidParams
	}
	if w.Disconnect {
		err := s.tokens.ReleaseFlowWorker(ctx, w.ID, time.Time{})
		if s.OnFlowChange != nil {
			s.OnFlowChange()
		}
		return nil, err
	}
	t, err := s.tokens.GetByPoolEmail(ctx, "googleflow", strings.ToLower(strings.TrimSpace(w.Email)))
	if err != nil {
		return nil, err
	}
	if t == nil || t.Status == "disabled" || t.Dead {
		return nil, googleflow.ErrAccount
	}
	now := time.Now()
	if w.Credits != nil && (*w.Credits < 0 || *w.Credits > 1e9 || math.Trunc(*w.Credits) != *w.Credits) {
		return nil, googleflow.ErrInvalidParams
	}
	if err := s.tokens.FlowHeartbeat(ctx, t.ID, w.ID, now, now.Add(-googleflow.WorkerTTL), w.Supports2K, w.Video, w.References); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, googleflow.ErrAccount
		}
		return nil, err
	}
	if w.Credits != nil {
		if _, err := s.models.Quotas().UpsertSnapshot(ctx, t.ID, "googleflow.credits", "credits", nil, w.Credits, nil); err != nil {
			return nil, err
		}
	}
	if s.OnFlowChange != nil && (t.Status != "active" || t.Value != w.ID || w.Credits != nil) {
		s.OnFlowChange()
	}
	if w.Heartbeat {
		return nil, nil
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for time.Since(now) < 14*time.Second {
		enabled, err := providerEnabled(ctx, s.settingsReader(), "googleflow")
		if err != nil || !enabled {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(5 * time.Second):
				return nil, err
			}
		}
		job, err := s.models.Dispatch().ClaimFlow(ctx, t.ID, w.ID, time.Now())
		if err != nil || job != nil {
			return job, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-tick.C:
		}
	}
	return nil, nil
}

// Only the claiming worker may complete this attempt. No remote URLs or
// arbitrary object keys are accepted from the browser.
func (s *V1Service) CompleteFlow(ctx context.Context, id, worker, accountID string, failed bool, body io.ReadCloser) error {
	job, err := s.models.Dispatch().FlowStatus(ctx, id, accountID)
	if err != nil || worker == "" || job.WorkerID != worker || time.Now().After(job.ExpiresAt) {
		return googleflow.ErrAccount
	}
	if job.Result != "" {
		return nil
	}
	if failed {
		return s.models.Dispatch().FinishFlow(ctx, id, worker, "failed")
	}
	limit := netguard.MaxImageBytes
	if job.Kind == "video" {
		limit = 128 << 20
	}
	data, err := readProviderArtifact(body, "", netguard.MediaKind(job.Kind), limit)
	if err != nil {
		return googleflow.ErrInvalidParams
	}
	ct := netguard.DetectMediaType(data)
	ext, ok := netguard.MediaExtension(ct)
	if !ok || (job.Kind == "video" && ct != "video/mp4") {
		return googleflow.ErrInvalidParams
	}
	if job.Kind == "image" {
		if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
			return googleflow.ErrInvalidParams
		}
	}
	key := "flow/" + uuid.NewString() + "." + strings.TrimPrefix(ext, ".")
	if err := s.store.Put(ctx, key, data, ct); err != nil {
		return err
	}
	if err := s.models.Dispatch().FinishFlow(ctx, id, worker, key); err != nil {
		// A competing upload or cancellation can win after we wrote the file.
		checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if current, readErr := s.models.Dispatch().FlowStatus(checkCtx, id, accountID); readErr == nil && current.Result != key {
			_ = s.store.Delete(checkCtx, key)
		}
		return err
	}
	return nil
}

type flowPending string

func (flowPending) Error() string { return "Google Flow 任务已受理" }

func flowTaskID(err error) string {
	var pending flowPending
	if errors.As(err, &pending) {
		return string(pending)
	}
	return ""
}

func flowErrorClass(err error) (auth, quota, temporary, dead bool) {
	return false, false, errors.Is(err, googleflow.ErrTemporary), false
}

func flowFreeAccount(t model.TokenAccount) bool {
	return t.Meta["flow_2k"] != true
}

func (s *V1Service) flowCapabilities(ctx context.Context, route *model.ModelRoute, kind string) error {
	accounts, err := s.listSchedulingCached(ctx, route.Provider)
	if err != nil {
		return err
	}
	active := slices.DeleteFunc(accounts, func(t model.TokenAccount) bool {
		return !accountDispatchable(t, route.Provider, kind, route.LogicalModelID, "", time.Now())
	})
	eligible, err := s.collectRouteAccounts(withDispatchRoute(ctx, *route, 0), *route, active, false, true)
	if err != nil || len(eligible) == 0 {
		return err
	}
	var size2K, refs bool
	for _, t := range eligible {
		size2K = size2K || !flowFreeAccount(t)
		refs = refs || t.Meta["flow_refs"] == true
	}
	profiles := model.DecodeCapabilityProfiles(route.Capabilities)
	for i := range profiles {
		if kind == "image" && !size2K {
			profiles[i].Resolutions = []string{"1K"}
		}
		if !refs {
			profiles[i].Operations = []string{"generation"}
			profiles[i].MaxReferenceImages, profiles[i].MaxReferenceMedia = 0, 0
			profiles[i].ReferenceMode = "none"
		}
	}
	route.Capabilities, err = json.Marshal(profiles)
	return err
}

func (s *V1Service) generateGoogleFlow(ctx context.Context, eventID string, item *model.ModelConfig, accountID string, images []string, req googleflow.Request) ([]byte, string, error) {
	active, err := s.loadActivePool(ctx, "googleflow", item.Type, item.ID, accountID)
	if err != nil {
		return nil, "", err
	}
	if s.store == nil || !s.store.Configured() {
		return nil, "", ErrProviderTemporary
	}
	if item.ID == "nano-banana-3" && strings.EqualFold(req.Resolution, "2K") {
		active = slices.DeleteFunc(active, flowFreeAccount)
	}
	if len(images) > 0 {
		active = slices.DeleteFunc(active, func(t model.TokenAccount) bool { return t.Meta["flow_refs"] != true })
	}
	req.Model = item.UpstreamModel
	req.References, err = decodeReferenceImages(images, item.MaxReferenceImages)
	if err != nil {
		return nil, "", err
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, "", err
	}
	var file string
	data, err := s.runPoolWithFailover(ctx, eventID, "googleflow", active, item.Type, func(token model.TokenAccount) ([]byte, error) {
		job := &model.FlowJob{AccountID: token.ID, WorkerID: token.Value, Kind: item.Type, Payload: payload, ExpiresAt: time.Now().Add(googleflow.ClaimWindow)}
		if err := s.models.Dispatch().QueueFlow(ctx, eventID, dispatchRouteFromContext(ctx), job); err != nil {
			return nil, err
		}
		data, key, err := s.finishGoogleFlow(ctx, token.ID, job.ID)
		file = key
		return data, err
	}, flowErrorClass, nil, true)
	return data, file, err
}

// A queued job can fail over only after an atomic delete proves that no
// browser took it. A claimed job can only be polled using its original ID.
func (s *V1Service) finishGoogleFlow(ctx context.Context, accountID, id string) ([]byte, string, error) {
	dispatch := s.models.Dispatch()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		job, err := dispatch.FlowStatus(ctx, id, accountID)
		if err != nil || job.Result == "" && time.Now().After(job.ExpiresAt) {
			dropped, dropErr := dispatch.DropUnclaimedFlow(context.WithoutCancel(ctx), id)
			if dropErr == nil && dropped {
				return nil, "", googleflow.ErrTemporary
			}
			if err == nil {
				// A worker may have claimed it between the original read and
				// the conditional delete, extending the delivery deadline.
				fresh, readErr := dispatch.FlowStatus(ctx, id, accountID)
				if readErr == nil && (fresh.Result != "" || time.Now().Before(fresh.ExpiresAt)) {
					continue
				}
			}
			if errors.Is(err, gorm.ErrRecordNotFound) || err == nil {
				return nil, "", googleflow.ErrTaskFailed
			}
			return nil, "", flowPending(id)
		}
		if job.Result == "failed" {
			return nil, "", googleflow.ErrTaskFailed
		}
		if job.Result != "" {
			if job.Kind == "video" {
				return nil, job.Result, nil
			}
			resp, err := s.store.Get(ctx, job.Result, "")
			if err != nil {
				return nil, "", flowPending(id)
			}
			if resp.StatusCode != http.StatusOK {
				resp.Body.Close()
				return nil, "", flowPending(id)
			}
			data, err := readProviderArtifact(resp.Body, resp.Header.Get("Content-Type"), netguard.MediaImage, netguard.MaxImageBytes)
			if err != nil {
				return nil, "", flowPending(id)
			}
			return data, job.Result, nil
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			if dropped, err := dispatch.DropUnclaimedFlow(context.WithoutCancel(ctx), id); err == nil && dropped {
				return nil, "", ctx.Err()
			}
			return nil, "", flowPending(id)
		}
	}
}
