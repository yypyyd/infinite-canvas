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
