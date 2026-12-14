// Package googleflow calls the useapi.net Google Flow API for an already
// connected account. Never let the upstream load balancer pick the account.
package googleflow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/netguard"
)

const endpoint = "https://api.useapi.net/v1/google-flow/"

var (
	ErrAuth              = errors.New("useapi.net API Token 无效")
	ErrAccount           = errors.New("请在 useapi.net 确认此 Flow 邮箱已连接且状态正常")
	ErrSubscription      = errors.New("请检查 useapi.net 订阅状态")
	ErrTemporary         = errors.New("Google Flow 暂时不可用")
	ErrInvalidParams     = errors.New("Google Flow 请求参数不支持")
	ErrSubmissionUnknown = errors.New("Google Flow 提交结果未知")
	ErrTaskFailed        = errors.New("Google Flow 生成失败")
)

type Account struct {
	Email string
	Token string `json:"-"`
}

var api = &http.Client{
	Timeout:       4 * time.Minute,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Discard upstream error bodies and transport errors. They can include account
// details, request data or signed URLs. A lost POST response is not retryable.
func (a Account) request(ctx context.Context, path, contentType string, body []byte, out any) error {
	if a.Email == "" || a.Token == "" {
		return ErrAccount
	}
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	uncertain := ErrTemporary
	if path == "images" || path == "videos" {
		uncertain = ErrSubmissionUnknown
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint+path, bytes.NewReader(body))
	if err != nil {
		return ErrInvalidParams
	}
	req.Header.Set("Authorization", "Bearer "+a.Token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := api.Do(req)
	if err != nil {
		return uncertain
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated:
		if json.NewDecoder(io.LimitReader(resp.Body, 96<<20)).Decode(out) != nil {
			return uncertain
		}
		return nil
	case http.StatusUnauthorized:
		return ErrAuth
	case http.StatusPaymentRequired:
		return ErrSubscription
	case http.StatusBadRequest:
		return ErrInvalidParams
	case http.StatusNotFound, http.StatusGone:
		if strings.HasPrefix(path, "jobs/") {
			return ErrTaskFailed
		}
		return ErrAccount
	case http.StatusTooManyRequests, 596:
		return ErrTemporary
	case http.StatusForbidden:
		return ErrTaskFailed
	default:
		return uncertain
	}
}

type Balance struct {
	Credits         *float64
	UserPaygateTier string
}

func (a Account) Balance(ctx context.Context) (Balance, error) {
	var result struct {
		Health  string
		Credits Balance
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := a.request(ctx, "accounts/"+url.PathEscape(a.Email), "", nil, &result); err != nil {
		return Balance{}, err
	}
	if result.Health != "OK" {
		return Balance{}, ErrAccount
	}
	return result.Credits, nil
}

type Request struct {
	Model, Prompt, AspectRatio, Resolution string
	Duration                               int
	References                             [][]byte
}

type Media struct {
	MediaGenerationID string
	VideoURL          string
	Image             struct {
		GeneratedImage struct {
			MediaGenerationID string
			FifeURL           string
			EncodedImage      []byte
		}
	}
}

type Job struct {
	JobID    string
	Status   string
	Media    []Media
	Response struct{ Media []Media }
}

func (a Account) Submit(ctx context.Context, in Request) (Job, error) {
	path, refKey := "images", "reference_"
	payload := map[string]any{"email": a.Email, "model": in.Model, "prompt": in.Prompt, "count": 1, "aspectRatio": in.AspectRatio}
	if in.Duration > 0 {
		path, refKey = "videos", "referenceImage_"
		payload["async"], payload["duration"] = true, in.Duration
		payload["aspectRatio"] = map[string]string{"16:9": "landscape", "9:16": "portrait"}[in.AspectRatio]
	} else if in.Model == "nano-banana-3" {
		payload["resolution"] = strings.ToLower(in.Resolution)
	}
	for i, ref := range in.References {
		mime := netguard.DetectMediaType(ref)
		if len(ref) > 20<<20 || (mime != "image/jpeg" && mime != "image/png" && mime != "image/webp") {
			return Job{}, ErrInvalidParams
		}
		var asset struct {
			MediaGenerationID struct{ MediaGenerationID string }
		}
		if err := a.request(ctx, "assets/"+url.PathEscape(a.Email), mime, ref, &asset); err != nil {
			return Job{}, err
		}
		if asset.MediaGenerationID.MediaGenerationID == "" {
			return Job{}, ErrTemporary
		}
		payload[fmt.Sprintf("%s%d", refKey, i+1)] = asset.MediaGenerationID.MediaGenerationID
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Job{}, ErrInvalidParams
	}
	var job Job
	if err := a.request(ctx, path, "application/json", body, &job); err != nil {
		return Job{}, err
	}
	if job.JobID == "" || len(job.JobID) > 255 {
		return Job{}, ErrSubmissionUnknown
	}
	return job, nil
}

// Images normally finish in the POST. Async videos return a jobid and the
// result of GET jobs/{jobid} is nested under response.
func (a Account) Wait(ctx context.Context, job Job) (Media, error) {
	for {
		switch job.Status {
		case "failed":
			return Media{}, ErrTaskFailed
		case "completed":
			if len(job.Response.Media) > 0 {
				return job.Response.Media[0], nil
			}
			return Media{}, ErrTaskFailed
		case "":
			if len(job.Media) > 0 {
				return job.Media[0], nil
			}
		case "created", "started":
		default:
			return Media{}, ErrTemporary
		}
		select {
		case <-ctx.Done():
			return Media{}, ctx.Err()
		case <-time.After(5 * time.Second):
		}
		var next Job
		err := a.request(ctx, "jobs/"+url.PathEscape(job.JobID), "", nil, &next)
		if errors.Is(err, ErrTemporary) {
			continue
		}
		if err != nil {
			return Media{}, err
		}
		if next.JobID != job.JobID || next.Status == "" {
			return Media{}, ErrTemporary
		}
		job = next
	}
}

func (a Account) AssetURL(ctx context.Context, id string) (string, error) {
	var asset struct{ URL string }
	if err := a.request(ctx, "assets/"+url.PathEscape(id), "", nil, &asset); err != nil {
		return "", err
	}
	if asset.URL == "" {
		return "", ErrTemporary
	}
	return asset.URL, nil
}

// Only video assets support raw downloads. Keep authorization on the fixed
// API host, separate from the anonymous client that reads signed CDN URLs.
func (a Account) RawVideo(ctx context.Context, id string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"assets/"+url.PathEscape(id)+"?raw=true", nil)
	if err != nil || id == "" {
		return nil, "", ErrInvalidParams
	}
	req.Header.Set("Authorization", "Bearer "+a.Token)
	resp, err := api.Do(req)
	if err != nil {
		return nil, "", ErrTemporary
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, "", ErrTemporary
	}
	body, ct, err := netguard.GuardResponse(resp, netguard.MediaVideo, netguard.MaxVideoBytes)
	if err != nil {
		return nil, "", err
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	return data, ct, err
}
