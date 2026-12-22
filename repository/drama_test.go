package repository

import (
	"testing"

	"github.com/yypyyd/infinite-canvas/model"
)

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
