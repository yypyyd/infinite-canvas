// Package dramatest isolates the process-wide DB and model requester from other tests.
package dramatest

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
	"github.com/yypyyd/infinite-canvas/service"
)

func TestDramaReviewExistingVideo(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("requires ffmpeg")
	}
	dir := t.TempDir()
	config.Cfg = config.Config{StorageDriver: "sqlite", DatabaseDSN: ":memory:", LocalStoragePath: dir}
	db, err := repository.DB()
	if err != nil {
		t.Fatal(err)
	}
	clip := filepath.Join(dir, "shot.mp4")
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=duration=1.5:size=160x96:rate=24", "-c:v", "mpeg4", clip).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	user := model.User{ID: "u", Username: "u", OrganizationID: "org", Status: model.UserStatusActive, Role: model.UserRoleUser}
	project := model.DramaProject{ID: "p", OrganizationID: "org", UserID: "u", TextModel: "vision-test", ImageModel: "image-test", VideoModel: "video-test"}
	ep := model.DramaEpisode{ID: "ep", ProjectID: "p", OrganizationID: "org", UserID: "u", Status: model.DramaEpisodeStatusReview}
	for _, item := range []any{
		&user, &model.Organization{ID: "org", Name: "test", Status: "active"},
		&model.OrganizationMember{ID: "m", UserID: "u", OrganizationID: "org", Role: model.OrganizationRoleOwner},
		&project, &ep,
		&model.UserTextProvider{ID: "backup", UserID: "u", Modality: "text", Models: []string{"vision-backup"}, Enabled: true},
		&model.UserFile{ID: "f", OrganizationID: "org", UserID: "u", StorageKey: "video:sample", ObjectKey: "shot.mp4", StorageDriver: "local"},
		&model.DramaShot{ID: "s", ProjectID: "p", EpisodeID: "ep", OrganizationID: "org", VideoStorageKey: "video:sample", SelectedTakeID: "take", Status: "ready", UpdatedAt: "initial", DurationSec: 2},
		&model.DramaShotTake{ID: "take", ShotID: "s", ProjectID: "p", EpisodeID: "ep", OrganizationID: "org", Kind: "video", StorageKey: "video:sample", Status: "success"},
	} {
		if err := db.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}
	var response atomic.Value
	var checks atomic.Int32
	original := service.AgentAIRequester
	t.Cleanup(func() { service.AgentAIRequester = original })
	service.AgentAIRequester = func(_ context.Context, u model.AuthUser, path, _, requestID string, body []byte) []byte {
		if path != "/chat/completions" || !strings.HasPrefix(requestID, "drama-inspect:s:") || !strings.Contains(string(body), "data:image/jpeg;base64,") {
			t.Errorf("仅复检不应生成其他素材: %s %s", path, requestID)
			return []byte(`{"code":1,"msg":"unexpected"}`)
		}
		checks.Add(1)
		content := response.Load().(string)
		if content == "local-failure" {
			return []byte(`{"code":1,"msg":"质检任务创建失败"}`)
		}
		task, err := service.BeginGenerationTask(service.GenerationTaskInput{UserID: u.ID, OrganizationID: u.OrganizationID, RequestID: requestID, Model: "vision-test", Path: path, Modality: "text"})
		if err != nil {
			t.Errorf("质检任务未创建: %v", err)
			return nil
		}
		if content == "upstream-failure" {
			if strings.Contains(string(body), `"model":"vision-test"`) {
				if err := service.FinishGenerationTask(task, model.GenerationTaskStatusFailed, "连接中断"); err != nil {
					t.Error(err)
				}
				return []byte(`{"code":1,"msg":"连接中断，请稍后重试"}`)
			}
			content = `{"status":"passed","verdict":"keep","summary":"备用检查通过","issues":[]}`
		}
		if err = service.FinishGenerationTask(task, model.GenerationTaskStatusSuccess, ""); err != nil {
			t.Error(err)
		}
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
		return out
	}
	auth := model.PublicUser(user)
	for _, step := range []struct {
		reply   string
		status  model.DramaEpisodeStatus
		inspect string
	}{
		{"invalid", model.DramaEpisodeStatusReview, "unavailable"},
		{"local-failure", model.DramaEpisodeStatusReview, "unavailable"},
		{`{"status":"needs_revision","verdict":"regenerate","summary":"动作错位","issues":["人物错位"],"revisedPrompt":"修正位置"}`, model.DramaEpisodeStatusReview, "needs_revision"},
		{"upstream-failure", model.DramaEpisodeStatusCompleted, "passed"},
		{"first-shot-outage", model.DramaEpisodeStatusReview, "unavailable"},
	} {
		pilot := step.reply == "first-shot-outage"
		if pilot {
			if err := db.Model(&model.DramaShot{}).Where("id = ?", "s").Update("inspect_basis", "").Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&model.DramaShot{ID: "second", SortOrder: 2, ProjectID: "p", EpisodeID: "ep", OrganizationID: "org", KeyframeStorageKey: "pending-frame", Status: "pending"}).Error; err != nil {
				t.Fatal(err)
			}
		}
		response.Store(step.reply)
		before := checks.Load()
		if _, err = service.StartDramaEpisodePipeline(auth, ep.ID, service.RunDramaPipelineInput{InspectOnly: !pilot}); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			ep, _, err = repository.GetDramaEpisode("org", "ep")
			if err != nil {
				t.Fatal(err)
			}
			if ep.Status != model.DramaEpisodeStatusRunning {
				break
			}
			time.Sleep(30 * time.Millisecond)
		}
		s, _, err := repository.GetDramaShot("org", "s")
		if calls := checks.Load() - before; step.reply == "local-failure" && calls != 1 || step.reply == "upstream-failure" && calls != 2 {
			t.Fatalf("错误的主备尝试次数: %s %d", step.reply, calls)
		}
		if err != nil || ep.Status != step.status || s.InspectStatus != step.inspect || checks.Load() == before || len(s.Takes) != 1 || s.SelectedTakeID != "take" {
			t.Fatalf("期望 %s/%s，实际 %s/%s，%s %s err=%v", step.status, step.inspect, ep.Status, s.InspectStatus, ep.PipelineError, s.InspectSummary, err)
		}
		if pilot {
			second, ok, err := repository.GetDramaShot("org", "second")
			if err != nil || !ok || second.Status != "pending" || len(second.Takes) != 0 {
				t.Fatal("首镜检查失败后不应继续拍摄")
			}
		}
	}
}
