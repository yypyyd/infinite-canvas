package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
	"github.com/yypyyd/infinite-canvas/service"
)

var testMP4Sample = append([]byte{
	0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2',
	0x00, 0x00, 0x00, 0x00, 'm', 'p', '4', '2', 'i', 's', 'o', 'm',
}, make([]byte, 256)...)

func TestVideoPollDoesNotBlockOnSlowArchiveAndDeduplicatesDownloads(t *testing.T) {
	previous := config.Cfg
	previousWait := videoStatusArchiveWait
	videoStatusArchiveWait = 80 * time.Millisecond
	t.Cleanup(func() {
		config.Cfg = previous
		videoStatusArchiveWait = previousWait
	})
	dir := t.TempDir()
	config.Cfg = config.Config{
		StorageDriver: "sqlite",
		DatabaseDSN:   "file:video_archive_test?mode=memory&cache=shared",
		JWTSecret:     "test-secret-0123456789abcdef0123456789",
	}
	db, err := repository.DB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	var contentCalls atomic.Int32
	releaseContent := make(chan struct{})
	contentStarted := make(chan struct{}, 4)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/videos/evt-slow-muse":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"evt-slow-muse","object":"video","model":"muse-video","status":"completed","progress":100,"seconds":"30","size":"1280x720"}`))
		case "/v1/videos/evt-slow-muse/content":
			contentCalls.Add(1)
			select {
			case contentStarted <- struct{}{}:
			default:
			}
			<-releaseContent
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(testMP4Sample)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	nowText := time.Now().UTC().Format(time.RFC3339)
	org := model.Organization{
		ID:         "org-video-524",
		Name:       "Test Org",
		Slug:       "org-video-524",
		CreatedBy:  "user-video-524",
		Status:     "active",
		CreditMode: model.OrganizationCreditModePersonal,
		CreatedAt:  nowText,
		UpdatedAt:  nowText,
	}
	if err := db.Save(&org).Error; err != nil {
		t.Fatalf("save org: %v", err)
	}
	user := model.User{
		ID:             "user-video-524",
		Username:       "wahaha",
		Role:           model.UserRoleUser,
		Status:         model.UserStatusActive,
		OrganizationID: org.ID,
		Credits:        100,
		CreatedAt:      nowText,
		UpdatedAt:      nowText,
	}
	if err := db.Save(&user).Error; err != nil {
		t.Fatalf("save user: %v", err)
	}
	member := model.OrganizationMember{
		ID:             "mem-video-524",
		OrganizationID: org.ID,
		UserID:         user.ID,
		Role:           model.OrganizationRoleOwner,
		CreatedAt:      nowText,
		UpdatedAt:      nowText,
	}
	if err := db.Save(&member).Error; err != nil {
		t.Fatalf("save member: %v", err)
	}

	settings := model.Settings{
		Private: model.PrivateSetting{
			Storage: model.StorageSetting{
				Driver:    "local",
				LocalPath: filepath.Join(dir, "storage"),
			},
			Channels: []model.ModelChannel{
				{
					ID:       "ch-muse-test",
					Protocol: "openai",
					Name:     "Meta Muse Test",
					BaseURL:  upstream.URL,
					APIKey:   "test-key",
					Weight:   1,
					Enabled:  true,
					Models: []model.ChannelModel{
						{
							Model:           "muse-video",
							UpstreamModel:   "muse-video",
							Modality:        "video",
							Operations:      []string{"generation"},
							AspectRatios:    []string{"16:9"},
							ResolutionTiers: []string{"720p"},
							Durations:       []int{30},
						},
					},
				},
			},
		},
	}
	if _, err := repository.SaveSettings(settings, nowText); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	task := model.GenerationTask{
		ID:             "task-video-524",
		UserID:         user.ID,
		OrganizationID: org.ID,
		RequestID:      "req-video-524",
		Model:          "muse-video",
		UpstreamModel:  "muse-video",
		ChannelID:      "ch-muse-test",
		ChannelName:    "Meta Muse Test",
		Path:           "/videos",
		Modality:       "video",
		Operation:      "generation",
		ResolutionTier: "720p",
		Quantity:       30,
		Credits:        15,
		CreditSource:   model.CreditSourcePersonal,
		Status:         model.GenerationTaskStatusRunning,
		UpstreamTaskID: "evt-slow-muse",
		ResultJSON:     `{"id":"evt-slow-muse","object":"video","model":"muse-video","status":"queued","progress":0}`,
		CreatedAt:      nowText,
		UpdatedAt:      nowText,
	}
	if err := db.Create(&task).Error; err != nil {
		t.Fatalf("create task: %v", err)
	}

	authUser := model.PublicUser(user)
	authUser.OrganizationID = org.ID

	pollOnce := func() (int, map[string]any) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/videos/evt-slow-muse?model=muse-video&request_id=req-video-524", nil)
		req = req.WithContext(service.WithUser(req.Context(), authUser))
		rec := httptest.NewRecorder()
		AIVideo(rec, req, "evt-slow-muse")
		var payload map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &payload)
		return rec.Code, payload
	}

	// Simulate two polls arriving while the slow upstream video download is still in flight.
	// Poll #1 must return within a bounded time as "in_progress" (preventing Cloudflare 524),
	// and poll #2 must NOT start a second duplicate upstream download.
	type pollResult struct {
		code    int
		payload map[string]any
		elapsed time.Duration
	}
	firstDone := make(chan pollResult, 1)
	go func() {
		start := time.Now()
		code, payload := pollOnce()
		firstDone <- pollResult{code: code, payload: payload, elapsed: time.Since(start)}
	}()

	select {
	case <-contentStarted:
	case <-time.After(2 * time.Second):
		close(releaseContent)
		t.Fatal("upstream /content download did not start")
	}

	var first pollResult
	select {
	case first = <-firstDone:
	case <-time.After(1500 * time.Millisecond):
		close(releaseContent)
		t.Fatal("GET /api/v1/videos/:id blocked synchronously waiting for slow video archive (causes Cloudflare 524)")
	}
	if first.code != http.StatusOK || first.payload["status"] != "in_progress" {
		close(releaseContent)
		t.Fatalf("expected HTTP 200 in_progress while archiving, got code=%d payload=%v", first.code, first.payload)
	}

	// A concurrent second poll while the first archive is still downloading must not spawn a second download.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		code, payload := pollOnce()
		if code != http.StatusOK || payload["status"] != "in_progress" {
			t.Errorf("second poll expected 200 in_progress, got code=%d payload=%v", code, payload)
		}
	}()
	wg.Wait()

	// Calling /content while archiving is still running must return 503 + Retry-After instead of blocking or duplicating downloads.
	earlyContentReq := httptest.NewRequest(http.MethodGet, "/api/v1/videos/evt-slow-muse/content?model=muse-video&request_id=req-video-524", nil)
	earlyContentReq = earlyContentReq.WithContext(service.WithUser(earlyContentReq.Context(), authUser))
	earlyContentRec := httptest.NewRecorder()
	AIVideoContent(earlyContentRec, earlyContentReq, "evt-slow-muse")
	if earlyContentRec.Code != http.StatusServiceUnavailable || earlyContentRec.Header().Get("Retry-After") != "3" {
		close(releaseContent)
		t.Fatalf("early /content expected 503 Retry-After=3, got code=%d retry=%q", earlyContentRec.Code, earlyContentRec.Header().Get("Retry-After"))
	}

	if calls := contentCalls.Load(); calls != 1 {
		close(releaseContent)
		t.Fatalf("expected exactly 1 upstream /content download, got %d", calls)
	}

	// Now let the slow download finish; next poll should return completed + storage_key.
	close(releaseContent)

	deadline := time.Now().Add(3 * time.Second)
	var finalPayload map[string]any
	for time.Now().Before(deadline) {
		code, payload := pollOnce()
		if code == http.StatusOK && payload["status"] == "completed" {
			finalPayload = payload
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if finalPayload == nil {
		t.Fatal("video poll never transitioned to completed after archive finished")
	}
	storageKey, _ := finalPayload["storage_key"].(string)
	if storageKey == "" {
		t.Fatalf("completed poll missing storage_key: %v", finalPayload)
	}
	if calls := contentCalls.Load(); calls != 1 {
		t.Fatalf("expected upstream /content to be downloaded only once total, got %d", calls)
	}

	// Subsequent /content request must serve the archived local MP4 without hitting upstream again.
	contentReq := httptest.NewRequest(http.MethodGet, "/api/v1/videos/evt-slow-muse/content?model=muse-video&request_id=req-video-524", nil)
	contentReq = contentReq.WithContext(service.WithUser(contentReq.Context(), authUser))
	contentRec := httptest.NewRecorder()
	AIVideoContent(contentRec, contentReq, "evt-slow-muse")
	if contentRec.Code != http.StatusOK || contentRec.Header().Get("X-Storage-Key") != storageKey || contentRec.Body.Len() != len(testMP4Sample) {
		t.Fatalf("archived /content failed: code=%d key=%q len=%d", contentRec.Code, contentRec.Header().Get("X-Storage-Key"), contentRec.Body.Len())
	}
	if calls := contentCalls.Load(); calls != 1 {
		t.Fatalf("archived /content unexpectedly hit upstream again: calls=%d", calls)
	}
}

func TestMarkVideoStatusInProgress(t *testing.T) {
	openAI := markVideoStatusInProgress([]byte(`{"id":"evt-1","status":"completed","progress":100,"completed_at":1700000000,"storage_key":"stale"}`))
	var parsed map[string]any
	if err := json.Unmarshal(openAI, &parsed); err != nil {
		t.Fatalf("unmarshal openAI: %v", err)
	}
	if parsed["status"] != "in_progress" || parsed["progress"] != float64(95) || parsed["completed_at"] != nil {
		t.Fatalf("unexpected openAI in_progress payload: %v", parsed)
	}
	if _, hasKey := parsed["storage_key"]; hasKey {
		t.Fatalf("expected storage_key to be cleared: %v", parsed)
	}

	wrapped := markVideoStatusInProgress([]byte(`{"code":0,"data":{"id":"evt-2","status":"succeeded","done":true}}`))
	var wrappedParsed map[string]any
	if err := json.Unmarshal(wrapped, &wrappedParsed); err != nil {
		t.Fatalf("unmarshal wrapped: %v", err)
	}
	data, _ := wrappedParsed["data"].(map[string]any)
	if data["status"] != "in_progress" || data["done"] != false {
		t.Fatalf("unexpected wrapped in_progress payload: %v", wrappedParsed)
	}
}

func TestFailedVideoTaskShortCircuitsPollWithoutUpstreamCall(t *testing.T) {
	previous := config.Cfg
	t.Cleanup(func() { config.Cfg = previous })
	config.Cfg = config.Config{
		StorageDriver: "sqlite",
		DatabaseDSN:   "file:video_archive_test?mode=memory&cache=shared",
		JWTSecret:     "test-secret-0123456789abcdef0123456789",
	}
	db, err := repository.DB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	nowText := time.Now().UTC().Format(time.RFC3339)
	task := model.GenerationTask{
		ID:             "task-video-failed-1",
		UserID:         "user-video-failed-1",
		OrganizationID: "org-video-failed-1",
		RequestID:      "req-video-failed-1",
		Model:          "muse-video",
		UpstreamModel:  "muse-video",
		ChannelID:      "ch-nonexistent",
		ChannelName:    "Missing Channel",
		Path:           "/videos",
		Modality:       "video",
		Status:         model.GenerationTaskStatusFailed,
		UpstreamTaskID: "evt-failed-1",
		ErrorMessage:   "生成任务超时已返还算力",
		CreatedAt:      nowText,
		UpdatedAt:      nowText,
	}
	if err := db.Save(&task).Error; err != nil {
		t.Fatalf("save failed task: %v", err)
	}
	authUser := model.AuthUser{ID: task.UserID, OrganizationID: task.OrganizationID}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/videos/evt-failed-1?model=muse-video&request_id=req-video-failed-1", nil)
	req = req.WithContext(service.WithUser(req.Context(), authUser))
	rec := httptest.NewRecorder()
	AIVideo(rec, req, "evt-failed-1")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 video failed payload, got %d body=%s", rec.Code, rec.Body.String())
	}
	var payload struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Error  struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode failed payload: %v", err)
	}
	if payload.Status != "failed" || payload.Error.Message != "生成任务超时已返还算力" {
		t.Fatalf("unexpected failed payload: %+v", payload)
	}
}
