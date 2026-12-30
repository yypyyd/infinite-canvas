package repository

import (
	"errors"
	"testing"

	"github.com/yypyyd/infinite-canvas/model"
)

func TestDramaAdaptCommitProtectsEditedDrafts(t *testing.T) {
	db := setupLedgerTestDB(t)
	if err := db.AutoMigrate(&model.DramaVolume{}, &model.DramaProject{}, &model.DramaShot{}, &model.DramaEpisode{}); err != nil {
		t.Fatal(err)
	}
	vol := model.DramaVolume{ID: "volume", ProjectID: "project", OrganizationID: "org", AdaptRunID: "current", Status: "adapting", AdaptCheckpoint: "checkpoint"}
	drafts := []model.DramaEpisode{
		{ID: "one", ProjectID: "project", OrganizationID: "org", Status: model.DramaEpisodeStatusDraft, UpdatedAt: "v1"},
		{ID: "two", ProjectID: "project", OrganizationID: "org", Status: model.DramaEpisodeStatusDraft, UpdatedAt: "v1"},
	}
	for _, item := range []any{&vol, &model.DramaProject{ID: "project", OrganizationID: "org"}, &drafts} {
		if err := db.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := UpdateDramaAdapt("org", vol.ID, "expired", map[string]any{"status": "failed"}); !errors.Is(err, ErrWorkspaceVersionConflict) {
		t.Fatalf("过期编剧任务未被拦截 %v", err)
	}
	if err := db.Model(&model.DramaEpisode{}).Where("id=?", "two").Updates(map[string]any{"script": "手动修改", "updated_at": "v2"}).Error; err != nil {
		t.Fatal(err)
	}
	vol.Status = "adapted"
	err := CommitDramaAdapt(vol, drafts, []model.DramaEpisode{{ID: "new", ProjectID: "project", OrganizationID: "org", EpisodeNo: 1}}, nil)
	if !errors.Is(err, ErrWorkspaceVersionConflict) {
		t.Fatalf("写入冲突未回滚 %v", err)
	}
	current, _, _ := GetDramaVolume("org", vol.ID)
	if current.Status != "adapting" || current.AdaptCheckpoint != "checkpoint" {
		t.Fatal("事务失败后丢失进度")
	}
	if _, ok, _ := GetDramaEpisode("org", "one"); !ok {
		t.Fatal("第一集被错误删除")
	}
	if ep, ok, _ := GetDramaEpisode("org", "two"); !ok || ep.Script != "手动修改" {
		t.Fatal("用户修改被覆盖")
	}
}

func TestDramaInspectionWriteIsVersionBound(t *testing.T) {
	db := setupLedgerTestDB(t)
	if err := db.AutoMigrate(&model.DramaShot{}, &model.DramaShotTake{}, &model.DramaEpisode{}); err != nil {
		t.Fatal(err)
	}
	s := model.DramaShot{ID: "shot", EpisodeID: "ep", OrganizationID: "org", SelectedTakeID: "t1", VideoStorageKey: "video", UpdatedAt: "v1", Title: "原镜头"}
	if err := db.Create(&s).Error; err != nil {
		t.Fatal(err)
	}
	s.Title = "不得覆盖用户编辑"
	s.UpdatedAt = "v2"
	s.InspectStatus, s.InspectVerdict, s.InspectBasis = "passed", "keep", "current"
	s.Subtitles = []model.DramaSubtitleLine{{Text: "你好", StartSec: 2.5, EndSec: 3.1}}
	if ok, err := SaveDramaInspection(s, "v1"); err != nil || !ok {
		t.Fatalf("无法保存当前检查: %v", err)
	}
	s.InspectStatus = "unavailable"
	if ok, err := SaveDramaInspection(s, "v1"); err != nil || ok {
		t.Fatalf("迟到的检查被错误写入: %v", err)
	}
	got, ok, err := GetDramaShot("org", "shot")
	if err != nil || !ok || got.Title != "原镜头" || got.InspectStatus != "passed" || len(got.Subtitles) != 1 || got.Subtitles[0].StartSec != 2.5 {
		t.Fatalf("写回内容错误: %+v %v", got, err)
	}
}

func TestDramaClearTTSStorageSkipsLockedShots(t *testing.T) {
	db := setupLedgerTestDB(t)
	if err := db.AutoMigrate(&model.DramaProject{}, &model.DramaEpisode{}, &model.DramaShot{}, &model.DramaShotTake{}); err != nil {
		t.Fatal(err)
	}
	ts := "2026-12-31T00:00:00Z"
	proj := model.DramaProject{ID: "p-lock", OrganizationID: "org", Title: "锁镜配音保护", CreatedAt: ts, UpdatedAt: ts}
	ep := model.DramaEpisode{ID: "e-lock", OrganizationID: "org", ProjectID: "p-lock", EpisodeNo: 1, Title: "第一集", CreatedAt: ts, UpdatedAt: ts}
	if err := db.Create(&proj).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ep).Error; err != nil {
		t.Fatal(err)
	}
	locked := model.DramaShot{ID: "s-locked", OrganizationID: "org", EpisodeID: "e-lock", SortOrder: 1, Locked: true, SpeakerAssetID: "sp-1", Dialogue: "住手！", AudioMode: "tts", AudioStorageKey: "tts/locked.mp3", AudioDurationMS: 1200, CreatedAt: ts, UpdatedAt: ts}
	unlocked := model.DramaShot{ID: "s-open", OrganizationID: "org", EpisodeID: "e-lock", SortOrder: 2, Locked: false, SpeakerAssetID: "sp-1", Dialogue: "再来！", AudioMode: "tts", AudioStorageKey: "tts/open.mp3", AudioDurationMS: 900, CreatedAt: ts, UpdatedAt: ts}
	otherSp := model.DramaShot{ID: "s-other", OrganizationID: "org", EpisodeID: "e-lock", SortOrder: 3, Locked: false, SpeakerAssetID: "sp-2", Dialogue: "旁观", AudioMode: "tts", AudioStorageKey: "tts/other.mp3", AudioDurationMS: 900, CreatedAt: ts, UpdatedAt: ts}
	for _, s := range []*model.DramaShot{&locked, &unlocked, &otherSp} {
		if err := db.Create(s).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := ClearDramaTTSStorageBySpeakers("org", "p-lock", []string{"sp-1"}, ts); err != nil {
		t.Fatal(err)
	}
	var l, u, o model.DramaShot
	if err := db.First(&l, "id = ?", "s-locked").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&u, "id = ?", "s-open").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&o, "id = ?", "s-other").Error; err != nil {
		t.Fatal(err)
	}
	if l.AudioStorageKey != "tts/locked.mp3" || l.AudioDurationMS != 1200 {
		t.Fatalf("locked shot TTS must never be cleared: %+v", l)
	}
	if u.AudioStorageKey != "" || u.AudioDurationMS != 0 {
		t.Fatalf("unlocked stale TTS must be cleared for re-synthesis: %+v", u)
	}
	if o.AudioStorageKey != "tts/other.mp3" {
		t.Fatalf("other speaker TTS must not be touched: %+v", o)
	}
}
