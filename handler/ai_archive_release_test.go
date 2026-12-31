package handler

import (
	"context"
	"encoding/base64"
	"path/filepath"
	"testing"
	"time"

	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
	"github.com/yypyyd/infinite-canvas/service"
)

func TestArchivePoolImageReleasesGatewayCopyOnlyAfterSuccess(t *testing.T) {
	previous := config.Cfg
	t.Cleanup(func() { config.Cfg = previous })
	dir := t.TempDir()
	config.Cfg = config.Config{
		StorageDriver: "sqlite",
		DatabaseDSN:   "file:ai_archive_release_test?mode=memory&cache=shared",
		JWTSecret:     "test-secret-0123456789abcdef0123456789",
	}
	db, err := repository.DB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	nowText := time.Now().UTC().Format(time.RFC3339)
	org := model.Organization{ID: "org-archive-rel", Name: "Test Org", Slug: "org-archive-rel", CreatedBy: "user-archive-rel", Status: "active", CreditMode: model.OrganizationCreditModePersonal, CreatedAt: nowText, UpdatedAt: nowText}
	if err := db.Save(&org).Error; err != nil {
		t.Fatalf("save org: %v", err)
	}
	t.Cleanup(func() {
		db.Where("organization_id = ?", org.ID).Delete(&model.UserFile{})
		db.Where("organization_id = ?", org.ID).Delete(&model.UserFileUploadReservation{})
		db.Where("id = ?", "user-archive-rel").Delete(&model.User{})
		db.Where("id = ?", "mem-archive-rel").Delete(&model.OrganizationMember{})
		db.Where("id = ?", org.ID).Delete(&model.Organization{})
	})
	user := model.User{ID: "user-archive-rel", Username: "archive-rel", Role: model.UserRoleUser, Status: model.UserStatusActive, OrganizationID: org.ID, Credits: 100, CreatedAt: nowText, UpdatedAt: nowText}
	if err := db.Save(&user).Error; err != nil {
		t.Fatalf("save user: %v", err)
	}
	member := model.OrganizationMember{ID: "mem-archive-rel", OrganizationID: org.ID, UserID: user.ID, Role: model.OrganizationRoleOwner, CreatedAt: nowText, UpdatedAt: nowText}
	if err := db.Save(&member).Error; err != nil {
		t.Fatalf("save member: %v", err)
	}
	settings := model.Settings{Private: model.PrivateSetting{Storage: model.StorageSetting{Driver: "local", LocalPath: filepath.Join(dir, "storage")}}}
	if _, err := repository.SaveSettings(settings, nowText); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	previousRelease := releasePoolImageArtifact
	t.Cleanup(func() { releasePoolImageArtifact = previousRelease })
	var released []string
	releasePoolImageArtifact = func(ctx context.Context, requestID string) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Errorf("release context should carry a deadline")
		}
		released = append(released, requestID)
		return nil
	}

	authUser := model.PublicUser(user)
	authUser.OrganizationID = org.ID
	task := model.GenerationTask{ID: "task-img-release", RequestID: "req-img-release", ChannelID: service.BuiltinPoolChannelID, ChannelName: service.BuiltinPoolChannelName, Modality: "image"}
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)
	encoded := base64.StdEncoding.EncodeToString(png)
	body := []byte(`{"created":1,"data":[{"b64_json":"` + encoded + `"}]}`)

	_, keys := archiveImageGenerationResponseWithOptions(context.Background(), authUser, task, body, "url", "")
	if len(keys) != 1 {
		t.Fatalf("archive should store one image, got %v", keys)
	}
	if len(released) != 1 || released[0] != "req-img-release" {
		t.Fatalf("expected pool copy release after archive, got %v", released)
	}

	released = nil
	task.ID, task.RequestID, task.ChannelID, task.ChannelName = "task-img-custom", "req-img-custom", "custom-channel", "自定义渠道"
	_, keys = archiveImageGenerationResponseWithOptions(context.Background(), authUser, task, body, "url", "")
	if len(keys) != 1 || len(released) != 0 {
		t.Fatalf("non-pool channel must not release pool copy: keys=%v released=%v", keys, released)
	}

	task.ID, task.RequestID, task.ChannelID, task.ChannelName = "task-img-bad", "req-img-bad", service.BuiltinPoolChannelID, service.BuiltinPoolChannelName
	badBody := []byte(`{"created":1,"data":[{"b64_json":"!!!"}]}`)
	_, keys = archiveImageGenerationResponseWithOptions(context.Background(), authUser, task, badBody, "url", "")
	if len(keys) != 0 || len(released) != 0 {
		t.Fatalf("failed archive must keep the pool copy for retry: keys=%v released=%v", keys, released)
	}
}
