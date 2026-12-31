package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"github.com/yypyyd/infinite-canvas/gateway/internal/repo"
	"github.com/yypyyd/infinite-canvas/gateway/internal/storage"
	"gorm.io/gorm"
)

func artifactReleaseDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })
	if err := db.AutoMigrate(&model.EventLog{}, &model.SiteSetting{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func writeArtifact(t *testing.T, root, key string, age time.Duration) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ts := time.Now().Add(-age)
	if err := os.Chtimes(p, ts, ts); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseImageArtifactDeletesPoolCopyAndKeepsEvent(t *testing.T) {
	db := artifactReleaseDB(t)
	root := t.TempDir()
	store := storage.NewLocal(root)
	events := repo.NewEventRepository(db)
	svc := &V1Service{events: events, store: store}
	ctx := t.Context()
	file := builtinArtifactDir() + "/img-1.png"
	writeArtifact(t, root, file, time.Minute)
	writeArtifact(t, root, ThumbKey(file), time.Minute)
	event := model.EventLog{ID: "evt-img-1", APICredentialID: model.BuiltinCredentialID, RequestID: "req-1", Source: "v1", Kind: "image", Status: "success", File: file, TS: time.Now()}
	if err := db.Create(&event).Error; err != nil {
		t.Fatal(err)
	}

	if err := svc.ReleaseImageArtifact(ctx, "req-1"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{file, ThumbKey(file)} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(key))); !os.IsNotExist(err) {
			t.Fatalf("pool copy %s still exists (err=%v)", key, err)
		}
	}
	stored, err := events.GetByID(ctx, event.ID)
	if err != nil || stored == nil {
		t.Fatalf("event lookup failed: %v", err)
	}
	if stored.File != "" || stored.Status != "success" || stored.RequestID != "req-1" {
		t.Fatalf("event should keep accounting fields without file: %+v", stored)
	}
	// Repeating the release (or releasing an unknown request) is a no-op.
	if err := svc.ReleaseImageArtifact(ctx, "req-1"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReleaseImageArtifact(ctx, "missing"); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseImageArtifactIgnoresNonBuiltinFile(t *testing.T) {
	db := artifactReleaseDB(t)
	root := t.TempDir()
	store := storage.NewLocal(root)
	events := repo.NewEventRepository(db)
	svc := &V1Service{events: events, store: store}
	file := "anon/keep.png"
	writeArtifact(t, root, file, time.Minute)
	event := model.EventLog{ID: "evt-img-2", APICredentialID: model.BuiltinCredentialID, RequestID: "req-2", Source: "v1", Kind: "image", Status: "success", File: file, TS: time.Now()}
	if err := db.Create(&event).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.ReleaseImageArtifact(t.Context(), "req-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(file))); err != nil {
		t.Fatalf("non-builtin file was removed: %v", err)
	}
}

func TestReleaseVideoArtifactDeletesOnDemandCache(t *testing.T) {
	root := t.TempDir()
	store := storage.NewLocal(root)
	svc := &V1Service{store: store}
	key := "cache/vid/evt-video-1"
	writeArtifact(t, root, key, time.Minute)
	if err := svc.ReleaseVideoArtifact(t.Context(), "evt-video-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(key))); !os.IsNotExist(err) {
		t.Fatalf("video cache copy still exists (err=%v)", err)
	}
	if err := svc.ReleaseVideoArtifact(t.Context(), "not-an-event"); err != nil {
		t.Fatal(err)
	}
}

func TestShouldStoreImageThumbnail(t *testing.T) {
	if shouldStoreImageThumbnail(&APIPrincipal{Credential: &model.APICredential{ID: model.BuiltinCredentialID}}) {
		t.Fatal("built-in caller images are archived by 幻图 and must not leave pool thumbnails")
	}
	if !shouldStoreImageThumbnail(&APIPrincipal{TokenType: "admin"}) || !shouldStoreImageThumbnail(nil) {
		t.Fatal("admin tests should keep thumbnails for the pool gallery")
	}
}

func TestPruneMediaUsesShortRetentionForBuiltinCopies(t *testing.T) {
	db := artifactReleaseDB(t)
	root := t.TempDir()
	store := storage.NewLocal(root)
	events := repo.NewEventRepository(db)
	settings := repo.NewSiteSettingRepository(db, nil)
	if err := db.Create(&model.SiteSetting{Key: "artifacts.retention_days", Value: "30"}).Error; err != nil {
		t.Fatal(err)
	}
	oldBuiltin := builtinArtifactDir() + "/old.png"
	freshBuiltin := builtinArtifactDir() + "/fresh.png"
	oldVideoCache := "cache/vid/evt-video-old"
	keepOther := "anon/old.png"
	expireOther := "anon/expired.png"
	writeArtifact(t, root, oldBuiltin, 7*time.Hour)
	writeArtifact(t, root, freshBuiltin, time.Hour)
	writeArtifact(t, root, oldVideoCache, 7*time.Hour)
	writeArtifact(t, root, keepOther, 7*time.Hour)
	writeArtifact(t, root, expireOther, 31*24*time.Hour)
	for _, ev := range []model.EventLog{
		{ID: "evt-old", APICredentialID: model.BuiltinCredentialID, RequestID: "req-old", Source: "v1", Kind: "image", Status: "success", File: oldBuiltin, TS: time.Now()},
		{ID: "evt-fresh", APICredentialID: model.BuiltinCredentialID, RequestID: "req-fresh", Source: "v1", Kind: "image", Status: "success", File: freshBuiltin, TS: time.Now()},
	} {
		if err := db.Create(&ev).Error; err != nil {
			t.Fatal(err)
		}
	}
	m := &MaintenanceService{store: store, events: events, settings: settings}
	m.pruneMedia(t.Context())

	for _, key := range []string{oldBuiltin, oldVideoCache, expireOther} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(key))); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be pruned (err=%v)", key, err)
		}
	}
	for _, key := range []string{freshBuiltin, keepOther} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(key))); err != nil {
			t.Fatalf("expected %s to be kept: %v", key, err)
		}
	}
	stored, err := events.GetByID(t.Context(), "evt-old")
	if err != nil || stored == nil || stored.File != "" {
		t.Fatalf("pruned event should clear dangling file: %+v err=%v", stored, err)
	}
	fresh, err := events.GetByID(t.Context(), "evt-fresh")
	if err != nil || fresh == nil || fresh.File != freshBuiltin {
		t.Fatalf("fresh event file ref should stay: %+v err=%v", fresh, err)
	}
}
