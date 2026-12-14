package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"github.com/yypyyd/infinite-canvas/gateway/internal/netguard"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/googleflow"
)

func flowAccount(token model.TokenAccount) googleflow.Account {
	return googleflow.Account{Email: token.AccountEmail, Token: token.Value}
}

func googleFlowQuota(ctx context.Context, token model.TokenAccount) (map[string]any, error) {
	balance, err := flowAccount(token).Balance(ctx)
	if err != nil {
		return nil, err
	}
	if balance.Credits == nil {
		return unknownQuotaSnapshot(nil), nil
	}
	return map[string]any{"supported": true, "remaining": *balance.Credits, "flow_tier": balance.UserPaygateTier}, nil
}

// The upstream job ID contains the mailbox. Only the private dispatch row may
// carry it, never the public error or event message.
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
	return errors.Is(err, googleflow.ErrAuth) || errors.Is(err, googleflow.ErrAccount), false,
		errors.Is(err, googleflow.ErrTemporary) || errors.Is(err, googleflow.ErrSubscription), false
}

func flowFreeAccount(t model.TokenAccount) bool {
	return t.Meta["flow_tier"] == "PAYGATE_TIER_NOT_PAID"
}

// Hide Nano Banana 3's paid size when no eligible account can serve it.
func (s *V1Service) flowImageSizes(ctx context.Context, route *model.ModelRoute) error {
	accounts, err := s.listSchedulingCached(ctx, route.Provider)
	if err != nil {
		return err
	}
	paid := slices.DeleteFunc(accounts, func(t model.TokenAccount) bool {
		return flowFreeAccount(t) || !accountDispatchable(t, route.Provider, "image", route.LogicalModelID, "", time.Now())
	})
	eligible, err := s.collectRouteAccounts(ctx, *route, paid, false, false)
	if err != nil || len(eligible) > 0 {
		return err
	}
	profiles := model.DecodeCapabilityProfiles(route.Capabilities)
	for i := range profiles {
		profiles[i].Resolutions = []string{"1K"}
	}
	route.Capabilities, err = json.Marshal(profiles)
	return err
}

func (s *V1Service) generateGoogleFlow(ctx context.Context, eventID string, item *model.ModelConfig, accountID string, images []string, req googleflow.Request) ([]byte, string, error) {
	active, err := s.loadActivePool(ctx, "googleflow", item.Type, item.ID, accountID)
	if err != nil {
		return nil, "", err
	}
	if item.Type == "video" && (req.Duration <= 0 || s.store == nil || !s.store.Configured()) {
		return nil, "", ErrProviderTemporary
	}
	if item.ID == "nano-banana-3" && strings.EqualFold(req.Resolution, "2K") {
		active = slices.DeleteFunc(active, flowFreeAccount)
	}
	req.Model = item.UpstreamModel
	req.References, err = decodeReferenceImages(images, item.MaxReferenceImages)
	if err != nil {
		return nil, "", err
	}
	var file string
	data, err := s.runPoolWithFailover(ctx, eventID, "googleflow", active, item.Type, func(token model.TokenAccount) ([]byte, error) {
		account := flowAccount(token)
		job, err := account.Submit(ctx, req)
		if err != nil {
			return nil, err
		}
		bookCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.models.Dispatch().AcceptLatest(bookCtx, eventID, token.ID, dispatchRouteFromContext(ctx), job.JobID); err != nil {
			return nil, flowPending(job.JobID)
		}
		recordBookkeepingError("mark Flow rendering", s.events.SetPhase(bookCtx, eventID, "rendering"))
		data, key, err := s.finishGoogleFlow(ctx, eventID, item.Type, account, job)
		if err != nil && !errors.Is(err, googleflow.ErrTaskFailed) {
			return nil, flowPending(job.JobID)
		}
		file = key
		return data, err
	}, flowErrorClass, nil, true)
	return data, file, err
}

// The recovery path starts here too. Poll and download only, never POST again.
func (s *V1Service) finishGoogleFlow(ctx context.Context, eventID, kind string, account googleflow.Account, job googleflow.Job) ([]byte, string, error) {
	media, err := account.Wait(ctx, job)
	if err != nil {
		return nil, "", err
	}
	hosts := []string{"googleusercontent.com", "storage.googleapis.com", "cloudflarestorage.com"}
	if kind == "image" {
		img := media.Image.GeneratedImage
		if len(img.EncodedImage) > 0 && int64(len(img.EncodedImage)) <= netguard.MaxImageBytes {
			if _, _, err := detectImageArtifact(img.EncodedImage); err == nil {
				return img.EncodedImage, "", nil
			}
		}
		if img.FifeURL == "" && img.MediaGenerationID == "" {
			return nil, "", googleflow.ErrTaskFailed
		}
		signed := img.FifeURL
		data, err := downloadGeneratedArtifact(ctx, img.MediaGenerationID, func(ctx context.Context, id string) ([]byte, error) {
			if signed == "" && id != "" {
				var err error
				signed, err = account.AssetURL(ctx, id)
				if err != nil {
					return nil, err
				}
			}
			raw, _, err := downloadPublicArtifact(ctx, signed, hosts, "", netguard.MediaImage, netguard.MaxImageBytes)
			if err != nil && id != "" {
				signed = ""
			}
			return raw, err
		})
		return data, "", err
	}
	// Signed Flow URLs expire. Archive the MP4 before marking the job ready.
	if media.VideoURL == "" && media.MediaGenerationID == "" {
		return nil, "", googleflow.ErrTaskFailed
	}
	data, ct, err := downloadPublicArtifact(ctx, media.VideoURL, hosts, "", netguard.MediaVideo, netguard.MaxVideoBytes)
	if err != nil && media.MediaGenerationID != "" {
		data, ct, err = account.RawVideo(ctx, media.MediaGenerationID)
	}
	if err != nil {
		return nil, "", ErrProviderTemporary
	}
	key := "cache/vid/" + eventID + ".mp4"
	if err := s.store.Put(ctx, key, data, ct); err != nil {
		return nil, "", ErrProviderTemporary
	}
	return nil, key, nil
}
