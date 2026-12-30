package repository

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/yypyyd/infinite-canvas/model"
	"gorm.io/gorm"
)

func decodeDramaShotJSON(shot *model.DramaShot) {
	if shot.CharacterAssetIDs == nil {
		shot.CharacterAssetIDs = []string{}
	}
	if strings.TrimSpace(shot.CharacterAssetIDsJSON) != "" {
		var ids []string
		if json.Unmarshal([]byte(shot.CharacterAssetIDsJSON), &ids) == nil && ids != nil {
			shot.CharacterAssetIDs = ids
		}
	}
	if shot.PropAssetIDs == nil {
		shot.PropAssetIDs = []string{}
	}
	if strings.TrimSpace(shot.PropAssetIDsJSON) != "" {
		var ids []string
		if json.Unmarshal([]byte(shot.PropAssetIDsJSON), &ids) == nil && ids != nil {
			shot.PropAssetIDs = ids
		}
	}
	if shot.Subtitles == nil {
		shot.Subtitles = []model.DramaSubtitleLine{}
	}
	if strings.TrimSpace(shot.SubtitlesJSON) != "" {
		var lines []model.DramaSubtitleLine
		if json.Unmarshal([]byte(shot.SubtitlesJSON), &lines) == nil && lines != nil {
			shot.Subtitles = lines
		}
	}
	if shot.Takes == nil {
		shot.Takes = []model.DramaShotTake{}
	}
}

func encodeDramaShotJSON(shot *model.DramaShot) {
	if shot.CharacterAssetIDs == nil {
		shot.CharacterAssetIDs = []string{}
	}
	if shot.PropAssetIDs == nil {
		shot.PropAssetIDs = []string{}
	}
	if shot.Subtitles == nil {
		shot.Subtitles = []model.DramaSubtitleLine{}
	}
	b, _ := json.Marshal(shot.CharacterAssetIDs)
	shot.CharacterAssetIDsJSON = string(b)
	b, _ = json.Marshal(shot.PropAssetIDs)
	shot.PropAssetIDsJSON = string(b)
	b, _ = json.Marshal(shot.Subtitles)
	shot.SubtitlesJSON = string(b)
}

func compactNonEmptyKeys(keys ...string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

func ListDramaProjects(organizationID string) ([]model.DramaProject, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var projects []model.DramaProject
	if err := db.Where("organization_id = ?", organizationID).Order("updated_at desc").Find(&projects).Error; err != nil {
		return nil, err
	}
	if len(projects) == 0 {
		return projects, nil
	}
	ids := make([]string, len(projects))
	for i, p := range projects {
		ids[i] = p.ID
	}
	type countRow struct {
		ProjectID string
		Count     int
	}
	var epCounts, assetCounts []countRow
	_ = db.Model(&model.DramaEpisode{}).Select("project_id, count(*) as count").Where("organization_id = ? AND project_id IN ?", organizationID, ids).Group("project_id").Scan(&epCounts).Error
	_ = db.Model(&model.DramaAsset{}).Select("project_id, count(*) as count").Where("organization_id = ? AND project_id IN ?", organizationID, ids).Group("project_id").Scan(&assetCounts).Error
	epMap := map[string]int{}
	for _, row := range epCounts {
		epMap[row.ProjectID] = row.Count
	}
	assetMap := map[string]int{}
	for _, row := range assetCounts {
		assetMap[row.ProjectID] = row.Count
	}
	for i := range projects {
		projects[i].EpisodeCount = epMap[projects[i].ID]
		projects[i].AssetCount = assetMap[projects[i].ID]
	}
	return projects, nil
}

func GetDramaProject(organizationID, id string) (model.DramaProject, bool, error) {
	db, err := DB()
	if err != nil {
		return model.DramaProject{}, false, err
	}
	var item model.DramaProject
	err = db.Where("organization_id = ? AND id = ?", organizationID, id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.DramaProject{}, false, nil
	}
	return item, err == nil, err
}

func SaveDramaProject(item model.DramaProject) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		return tx.Save(&item).Error
	})
}

func DeleteDramaProject(organizationID, projectID, timestamp string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		var assets []model.DramaAsset
		if err := tx.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Find(&assets).Error; err != nil {
			return err
		}
		for _, a := range assets {
			if err := replaceUserFileReferences(tx, organizationID, "drama_asset", a.ID, "da-"+a.ID, nil, true, timestamp); err != nil {
				return err
			}
		}
		var episodes []model.DramaEpisode
		if err := tx.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Find(&episodes).Error; err != nil {
			return err
		}
		for _, ep := range episodes {
			if err := replaceUserFileReferences(tx, organizationID, "drama_episode", ep.ID, "de-"+ep.ID, nil, true, timestamp); err != nil {
				return err
			}
		}
		var shots []model.DramaShot
		if err := tx.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Find(&shots).Error; err != nil {
			return err
		}
		for _, s := range shots {
			if err := replaceUserFileReferences(tx, organizationID, "drama_shot", s.ID, "ds-"+s.ID, nil, true, timestamp); err != nil {
				return err
			}
		}
		if err := tx.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Delete(&model.DramaShotTake{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Delete(&model.DramaShot{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Delete(&model.DramaEpisode{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Delete(&model.DramaSourceChapter{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Delete(&model.DramaVolume{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Delete(&model.DramaAsset{}).Error; err != nil {
			return err
		}
		return tx.Where("organization_id = ? AND id = ?", organizationID, projectID).Delete(&model.DramaProject{}).Error
	})
}

func ListDramaAssets(organizationID, projectID string) ([]model.DramaAsset, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var items []model.DramaAsset
	err = db.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Order("kind asc, created_at asc").Find(&items).Error
	return items, err
}

func GetDramaAsset(organizationID, id string) (model.DramaAsset, bool, error) {
	db, err := DB()
	if err != nil {
		return model.DramaAsset{}, false, err
	}
	var item model.DramaAsset
	err = db.Where("organization_id = ? AND id = ?", organizationID, id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.DramaAsset{}, false, nil
	}
	return item, err == nil, err
}

func SaveDramaAsset(item model.DramaAsset, timestamp string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		if err := tx.Save(&item).Error; err != nil {
			return err
		}
		keys := compactNonEmptyKeys(item.ImageStorageKey, item.RefAudioStorageKey)
		if err := replaceUserFileReferences(tx, item.OrganizationID, "drama_asset", item.ID, "da-"+item.ID, keys, false, timestamp); err != nil {
			return err
		}
		if item.ImageStorageKey != "" {
			_ = tx.Model(&model.DramaProject{}).Where("organization_id = ? AND id = ? AND cover_storage_key = ''", item.OrganizationID, item.ProjectID).Update("cover_storage_key", item.ImageStorageKey).Error
		}
		return tx.Model(&model.DramaProject{}).Where("organization_id = ? AND id = ?", item.OrganizationID, item.ProjectID).Update("updated_at", timestamp).Error
	})
}

func DeleteDramaAsset(organizationID, id, timestamp string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		if err := replaceUserFileReferences(tx, organizationID, "drama_asset", id, "da-"+id, nil, true, timestamp); err != nil {
			return err
		}
		return tx.Where("organization_id = ? AND id = ?", organizationID, id).Delete(&model.DramaAsset{}).Error
	})
}

func ListDramaEpisodes(organizationID, projectID string) ([]model.DramaEpisode, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var items []model.DramaEpisode
	if err := db.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Order("episode_no asc, created_at asc").Find(&items).Error; err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return items, nil
	}
	epIDs := make([]string, len(items))
	for i, ep := range items {
		epIDs[i] = ep.ID
	}
	type shotStat struct {
		EpisodeID string
		Total     int
		Ready     int
		Passed    int
	}
	var stats []shotStat
	_ = db.Model(&model.DramaShot{}).
		Select("episode_id, count(*) as total, sum(case when video_storage_key <> '' then 1 else 0 end) as ready, sum(case when video_storage_key <> '' and status = 'ready' and inspect_status = 'passed' and inspect_basis <> '' then 1 else 0 end) as passed").
		Where("organization_id = ? AND episode_id IN ?", organizationID, epIDs).
		Group("episode_id").
		Scan(&stats).Error
	statMap := map[string]shotStat{}
	for _, s := range stats {
		statMap[s.EpisodeID] = s
	}
	for i := range items {
		items[i].ShotCount = statMap[items[i].ID].Total
		items[i].ReadyShotCount = statMap[items[i].ID].Ready
		items[i].PassedShotCount = statMap[items[i].ID].Passed
	}
	return items, nil
}

func GetDramaEpisode(organizationID, id string) (model.DramaEpisode, bool, error) {
	db, err := DB()
	if err != nil {
		return model.DramaEpisode{}, false, err
	}
	var item model.DramaEpisode
	err = db.Where("organization_id = ? AND id = ?", organizationID, id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.DramaEpisode{}, false, nil
	}
	return item, err == nil, err
}

func SaveDramaEpisode(item model.DramaEpisode, timestamp string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		if err := tx.Save(&item).Error; err != nil {
			return err
		}
		keys := compactNonEmptyKeys(item.ComposedStorageKey, item.BGMStorageKey)
		if err := replaceUserFileReferences(tx, item.OrganizationID, "drama_episode", item.ID, "de-"+item.ID, keys, false, timestamp); err != nil {
			return err
		}
		return tx.Model(&model.DramaProject{}).Where("organization_id = ? AND id = ?", item.OrganizationID, item.ProjectID).Update("updated_at", timestamp).Error
	})
}

func UpdateDramaEpisodePipeline(organizationID, episodeID, runID string, fields map[string]any) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	var updated bool
	err = transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		q := tx.Model(&model.DramaEpisode{}).Where("organization_id = ? AND id = ?", organizationID, episodeID)
		if runID != "" {
			q = q.Where("pipeline_run_id = ?", runID)
		}
		res := q.Updates(fields)
		updated = res.RowsAffected > 0
		return res.Error
	})
	return updated, err
}

func ClaimDramaEpisodePipelineLease(organizationID, episodeID, runID, token, nowTS, expiredBefore string) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	var ok bool
	err = transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		res := tx.Model(&model.DramaEpisode{}).
			Where("organization_id = ? AND id = ? AND status = ? AND pipeline_run_id = ? AND (pipeline_lease_token = '' OR pipeline_lease_token = ? OR pipeline_lease_at < ?)",
				organizationID, episodeID, model.DramaEpisodeStatusRunning, runID, token, expiredBefore).
			Updates(map[string]any{"pipeline_lease_token": token, "pipeline_lease_at": nowTS})
		ok = res.RowsAffected > 0
		return res.Error
	})
	return ok, err
}

func ListOrphanedDramaEpisodes(expiredBefore string, limit int) ([]model.DramaEpisode, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 20
	}
	var items []model.DramaEpisode
	err = db.Where("status = ? AND pipeline_run_id <> '' AND (pipeline_lease_at = '' OR pipeline_lease_at < ?)",
		model.DramaEpisodeStatusRunning, expiredBefore).Order("updated_at asc").Limit(limit).Find(&items).Error
	return items, err
}

func DeleteDramaEpisode(organizationID, episodeID, timestamp string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		var shots []model.DramaShot
		if err := tx.Where("organization_id = ? AND episode_id = ?", organizationID, episodeID).Find(&shots).Error; err != nil {
			return err
		}
		for _, s := range shots {
			if err := replaceUserFileReferences(tx, organizationID, "drama_shot", s.ID, "ds-"+s.ID, nil, true, timestamp); err != nil {
				return err
			}
		}
		if err := replaceUserFileReferences(tx, organizationID, "drama_episode", episodeID, "de-"+episodeID, nil, true, timestamp); err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND episode_id = ?", organizationID, episodeID).Delete(&model.DramaShotTake{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND episode_id = ?", organizationID, episodeID).Delete(&model.DramaShot{}).Error; err != nil {
			return err
		}
		return tx.Where("organization_id = ? AND id = ?", organizationID, episodeID).Delete(&model.DramaEpisode{}).Error
	})
}

func ListDramaShots(organizationID, episodeID string) ([]model.DramaShot, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var shots []model.DramaShot
	if err := db.Where("organization_id = ? AND episode_id = ?", organizationID, episodeID).Order("sort_order asc, created_at asc").Find(&shots).Error; err != nil {
		return nil, err
	}
	var takes []model.DramaShotTake
	if err := db.Where("organization_id = ? AND episode_id = ?", organizationID, episodeID).Order("created_at desc").Find(&takes).Error; err != nil {
		return nil, err
	}
	takesByShot := map[string][]model.DramaShotTake{}
	for _, t := range takes {
		takesByShot[t.ShotID] = append(takesByShot[t.ShotID], t)
	}
	for i := range shots {
		decodeDramaShotJSON(&shots[i])
		if list := takesByShot[shots[i].ID]; list != nil {
			shots[i].Takes = list
		}
	}
	return shots, nil
}

func GetDramaShot(organizationID, shotID string) (model.DramaShot, bool, error) {
	db, err := DB()
	if err != nil {
		return model.DramaShot{}, false, err
	}
	var shot model.DramaShot
	err = db.Where("organization_id = ? AND id = ?", organizationID, shotID).First(&shot).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.DramaShot{}, false, nil
	}
	if err != nil {
		return model.DramaShot{}, false, err
	}
	decodeDramaShotJSON(&shot)
	var takes []model.DramaShotTake
	if err := db.Where("organization_id = ? AND shot_id = ?", organizationID, shotID).Order("created_at desc").Find(&takes).Error; err != nil {
		return model.DramaShot{}, false, err
	}
	if takes != nil {
		shot.Takes = takes
	}
	return shot, true, nil
}

func syncDramaShotFileReferencesTx(tx *gorm.DB, shot model.DramaShot, timestamp string) error {
	keys := []string{shot.KeyframeStorageKey, shot.AudioStorageKey, shot.VideoStorageKey}
	var takes []model.DramaShotTake
	if err := tx.Select("storage_key").Where("organization_id = ? AND shot_id = ?", shot.OrganizationID, shot.ID).Find(&takes).Error; err != nil {
		return err
	}
	for _, t := range takes {
		keys = append(keys, t.StorageKey)
	}
	return replaceUserFileReferences(tx, shot.OrganizationID, "drama_shot", shot.ID, "ds-"+shot.ID, compactNonEmptyKeys(keys...), false, timestamp)
}

func SaveDramaShot(shot model.DramaShot, timestamp string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	encodeDramaShotJSON(&shot)
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		if err := tx.Save(&shot).Error; err != nil {
			return err
		}
		if err := syncDramaShotFileReferencesTx(tx, shot, timestamp); err != nil {
			return err
		}
		return tx.Model(&model.DramaEpisode{}).Where("organization_id = ? AND id = ?", shot.OrganizationID, shot.EpisodeID).Update("updated_at", timestamp).Error
	})
}

// SaveDramaInspection 只写本次检查的字段，禁止迟到的结果覆盖用户刚编辑、换版或删除的镜头。
func SaveDramaInspection(shot model.DramaShot, expectedUpdatedAt string) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	encodeDramaShotJSON(&shot)
	var saved bool
	err = transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		res := tx.Model(&model.DramaShot{}).
			Where("organization_id = ? AND id = ? AND updated_at = ? AND video_storage_key = ?", shot.OrganizationID, shot.ID, expectedUpdatedAt, shot.VideoStorageKey).
			Select("inspect_basis", "inspect_status", "inspect_verdict", "inspect_summary", "subtitles_json", "trim_start_sec", "trim_end_sec", "trim_auto", "video_duration_ms", "status", "error_message", "updated_at").Updates(&shot)
		saved = res.RowsAffected == 1
		if res.Error != nil || !saved || shot.SelectedTakeID == "" {
			return res.Error
		}
		return tx.Model(&model.DramaShotTake{}).Where("organization_id = ? AND shot_id = ? AND id = ?", shot.OrganizationID, shot.ID, shot.SelectedTakeID).
			Updates(map[string]any{"inspect_verdict": shot.InspectVerdict, "inspect_summary": shot.InspectSummary}).Error
	})
	return saved, err
}

func SaveDramaShotTake(take model.DramaShotTake, shot *model.DramaShot, timestamp string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		if err := tx.Save(&take).Error; err != nil {
			return err
		}
		if shot != nil {
			encodeDramaShotJSON(shot)
			if err := tx.Save(shot).Error; err != nil {
				return err
			}
			if err := syncDramaShotFileReferencesTx(tx, *shot, timestamp); err != nil {
				return err
			}
		} else {
			var existing model.DramaShot
			if err := tx.Where("organization_id = ? AND id = ?", take.OrganizationID, take.ShotID).First(&existing).Error; err == nil {
				if err := syncDramaShotFileReferencesTx(tx, existing, timestamp); err != nil {
					return err
				}
			}
		}
		return tx.Model(&model.DramaEpisode{}).Where("organization_id = ? AND id = ?", take.OrganizationID, take.EpisodeID).Update("updated_at", timestamp).Error
	})
}

func DeleteDramaShot(organizationID, shotID, timestamp string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		if err := replaceUserFileReferences(tx, organizationID, "drama_shot", shotID, "ds-"+shotID, nil, true, timestamp); err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND shot_id = ?", organizationID, shotID).Delete(&model.DramaShotTake{}).Error; err != nil {
			return err
		}
		return tx.Where("organization_id = ? AND id = ?", organizationID, shotID).Delete(&model.DramaShot{}).Error
	})
}

func DeleteUnlockedDramaShots(organizationID, episodeID, timestamp string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		var shots []model.DramaShot
		if err := tx.Where("organization_id = ? AND episode_id = ? AND locked = ?", organizationID, episodeID, false).Find(&shots).Error; err != nil {
			return err
		}
		if len(shots) == 0 {
			return nil
		}
		ids := make([]string, len(shots))
		for i, s := range shots {
			ids[i] = s.ID
			if err := replaceUserFileReferences(tx, organizationID, "drama_shot", s.ID, "ds-"+s.ID, nil, true, timestamp); err != nil {
				return err
			}
		}
		if err := tx.Where("organization_id = ? AND shot_id IN ?", organizationID, ids).Delete(&model.DramaShotTake{}).Error; err != nil {
			return err
		}
		return tx.Where("organization_id = ? AND id IN ?", organizationID, ids).Delete(&model.DramaShot{}).Error
	})
}

// ClearDramaTTSStorageBySpeakers 在角色预置音色被重新分配后，清除该项目内引用这些说话人且使用 TTS 模式的镜头旧配音缓存。
// 不触碰视频文件、首帧和镜头状态，只清 AudioStorageKey 与 AudioDurationMS 并同步文件引用。
func ClearDramaTTSStorageBySpeakers(organizationID, projectID string, speakerAssetIDs []string, timestamp string) error {
	if len(speakerAssetIDs) == 0 {
		return nil
	}
	episodes, err := ListDramaEpisodes(organizationID, projectID)
	if err != nil {
		return err
	}
	idSet := map[string]bool{}
	for _, id := range speakerAssetIDs {
		if id != "" {
			idSet[id] = true
		}
	}
	for _, ep := range episodes {
		shots, err := ListDramaShots(organizationID, ep.ID)
		if err != nil {
			return err
		}
		for _, s := range shots {
			if s.Locked || !idSet[s.SpeakerAssetID] || s.AudioMode == "native" || s.AudioStorageKey == "" {
				continue
			}
			if s.Dialogue == "" {
				continue
			}
			s.AudioStorageKey = ""
			s.AudioDurationMS = 0
			if err := SaveDramaShot(s, timestamp); err != nil {
				return err
			}
		}
	}
	return nil
}

func ReorderDramaShots(organizationID, episodeID string, shotIDs []string, timestamp string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		for idx, id := range shotIDs {
			if err := tx.Model(&model.DramaShot{}).
				Where("organization_id = ? AND episode_id = ? AND id = ?", organizationID, episodeID, id).
				Updates(map[string]any{"sort_order": idx + 1, "updated_at": timestamp}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&model.DramaEpisode{}).Where("organization_id = ? AND id = ?", organizationID, episodeID).Update("updated_at", timestamp).Error
	})
}

func GetUserProjectByID(organizationID, projectID string) (model.UserProject, bool, error) {
	db, err := DB()
	if err != nil {
		return model.UserProject{}, false, err
	}
	var item model.UserProject
	err = db.Where("organization_id = ? AND id = ? AND deleted_at = ''", organizationID, projectID).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.UserProject{}, false, nil
	}
	return item, err == nil, err
}

func ResetInFlightDramaStatuses(organizationID, projectID, episodeID, timestamp string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		if projectID != "" {
			if err := tx.Model(&model.DramaAsset{}).
				Where("organization_id = ? AND project_id = ? AND status = ? AND image_storage_key = ''", organizationID, projectID, "generating").
				Updates(map[string]any{"status": "idle", "active_request_id": "", "updated_at": timestamp}).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.DramaAsset{}).
				Where("organization_id = ? AND project_id = ? AND status = ? AND image_storage_key <> ''", organizationID, projectID, "generating").
				Updates(map[string]any{"status": "ready", "active_request_id": "", "updated_at": timestamp}).Error; err != nil {
				return err
			}
		}
		if episodeID != "" {
			inFlight := []string{"keyframe_running", "video_running", "inspecting"}
			if err := tx.Model(&model.DramaShot{}).
				Where("organization_id = ? AND episode_id = ? AND status IN ? AND video_storage_key = ''", organizationID, episodeID, inFlight).
				Updates(map[string]any{"status": "pending", "active_request_id": "", "updated_at": timestamp}).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.DramaShot{}).
				Where("organization_id = ? AND episode_id = ? AND status IN ? AND video_storage_key <> ''", organizationID, episodeID, inFlight).
				Updates(map[string]any{"status": "ready", "active_request_id": "", "updated_at": timestamp}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// FindLatestDramaGenerationTask locates the generation_tasks record belonging to an in-flight drama asset/shot.
// When activeRequestID is recorded it looks up by exact request_id; otherwise it falls back to the latest
// matching drama request_id pattern (recovering shots that started prior to a restart).
func FindLatestDramaGenerationTask(organizationID, activeRequestID, kind, entityID string) (model.GenerationTask, bool, error) {
	db, err := DB()
	if err != nil {
		return model.GenerationTask{}, false, err
	}
	var task model.GenerationTask
	if reqID := strings.TrimSpace(activeRequestID); reqID != "" {
		err = db.Where("organization_id = ? AND request_id = ?", organizationID, reqID).Order("created_at desc").First(&task).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.GenerationTask{}, false, nil
		}
		return task, err == nil, err
	}
	entityID = strings.TrimSpace(entityID)
	if entityID == "" {
		return model.GenerationTask{}, false, nil
	}
	var p1, p2 string
	switch kind {
	case "asset":
		p1 = "drama:%:asset:" + entityID + ":%"
		p2 = "drama-asset:" + entityID + ":%"
	case "kf":
		p1 = "drama:%:kf:" + entityID + ":%"
		p2 = "drama-kf:" + entityID + ":%"
	case "vid":
		p1 = "drama:%:vid:" + entityID + ":%"
		p2 = "drama-vid:" + entityID + ":%"
	default:
		return model.GenerationTask{}, false, nil
	}
	err = db.Where("organization_id = ? AND (request_id LIKE ? OR request_id LIKE ?)", organizationID, p1, p2).
		Order("created_at desc").First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.GenerationTask{}, false, nil
	}
	return task, err == nil, err
}

func ListDramaVolumes(organizationID, projectID string) ([]model.DramaVolume, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var items []model.DramaVolume
	if err := db.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Order("volume_no asc, created_at asc").Find(&items).Error; err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return items, nil
	}
	volIDs := make([]string, len(items))
	for i, v := range items {
		volIDs[i] = v.ID
	}
	type chapterStat struct {
		VolumeID string
		Cnt      int
		Words    int
	}
	var chStats []chapterStat
	_ = db.Model(&model.DramaSourceChapter{}).
		Select("volume_id, count(*) as cnt, coalesce(sum(word_count), 0) as words").
		Where("organization_id = ? AND volume_id IN ?", organizationID, volIDs).
		Group("volume_id").Scan(&chStats).Error
	chMap := make(map[string]chapterStat, len(chStats))
	for _, s := range chStats {
		chMap[s.VolumeID] = s
	}
	type epStat struct {
		VolumeID string
		Cnt      int
	}
	var epStats []epStat
	_ = db.Model(&model.DramaEpisode{}).
		Select("volume_id, count(*) as cnt").
		Where("organization_id = ? AND volume_id IN ?", organizationID, volIDs).
		Group("volume_id").Scan(&epStats).Error
	epMap := make(map[string]int, len(epStats))
	for _, s := range epStats {
		epMap[s.VolumeID] = s.Cnt
	}
	for i := range items {
		st := chMap[items[i].ID]
		items[i].ChapterCount = st.Cnt
		items[i].WordCount = st.Words
		items[i].EpisodeCount = epMap[items[i].ID]
	}
	return items, nil
}

func GetDramaVolume(organizationID, volumeID string) (model.DramaVolume, bool, error) {
	db, err := DB()
	if err != nil {
		return model.DramaVolume{}, false, err
	}
	var item model.DramaVolume
	err = db.Where("organization_id = ? AND id = ?", organizationID, volumeID).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.DramaVolume{}, false, nil
	}
	return item, err == nil, err
}

func SaveDramaVolume(item model.DramaVolume) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		return tx.Save(&item).Error
	})
}

func ClaimDramaAdapt(vol model.DramaVolume, previousTime string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		return updateDramaAdapt(tx, vol.OrganizationID, vol.ID, "updated_at = ?", previousTime, map[string]any{
			"status": vol.Status, "adapt_run_id": vol.AdaptRunID, "pace_mode": vol.PaceMode, "adapt_error": "", "adapt_message": vol.AdaptMessage,
			"adapt_checkpoint": vol.AdaptCheckpoint, "updated_at": vol.UpdatedAt,
		})
	})
}

func updateDramaAdapt(tx *gorm.DB, organizationID, volumeID, where, expected string, fields map[string]any) error {
	res := tx.Model(&model.DramaVolume{}).Where("organization_id = ? AND id = ?", organizationID, volumeID).Where(where, expected).Updates(fields)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrWorkspaceVersionConflict
	}
	return nil
}

func UpdateDramaAdapt(organizationID, volumeID, runID string, fields map[string]any) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		return updateDramaAdapt(tx, organizationID, volumeID, "adapt_run_id = ?", runID, fields)
	})
}

func ListDramaSourceChapters(organizationID, volumeID string) ([]model.DramaSourceChapter, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var items []model.DramaSourceChapter
	err = db.Where("organization_id = ? AND volume_id = ?", organizationID, volumeID).Order("chapter_no asc, created_at asc").Find(&items).Error
	return items, err
}

func SaveDramaSourceChapters(items []model.DramaSourceChapter) error {
	if len(items) == 0 {
		return nil
	}
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		return tx.CreateInBatches(&items, 100).Error
	})
}

func DeleteProjectVolumesAndChapters(organizationID, projectID string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		if err := tx.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Delete(&model.DramaSourceChapter{}).Error; err != nil {
			return err
		}
		return tx.Where("organization_id = ? AND project_id = ?", organizationID, projectID).Delete(&model.DramaVolume{}).Error
	})
}

// CommitDramaAdapt 整卷写完才替换选定草稿。用户在生成期间编辑或开拍的分集不允许被覆盖。
func CommitDramaAdapt(vol model.DramaVolume, drafts, episodes []model.DramaEpisode, assets []model.DramaAsset) error {
	if vol.AdaptRunID == "" || len(episodes) == 0 {
		return ErrWorkspaceVersionConflict
	}
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		if err := updateDramaAdapt(tx, vol.OrganizationID, vol.ID, "adapt_run_id = ?", vol.AdaptRunID, map[string]any{
			"status": vol.Status, "summary": vol.Summary, "adapt_message": vol.AdaptMessage, "adapt_error": "",
			"adapt_run_id": "", "adapt_checkpoint": "", "updated_at": vol.UpdatedAt,
		}); err != nil {
			return err
		}
		if err := tx.Model(&model.DramaProject{}).Where("organization_id = ? AND id = ?", vol.OrganizationID, vol.ProjectID).Update("updated_at", vol.UpdatedAt).Error; err != nil {
			return err
		}
		for _, ep := range drafts {
			res := tx.Where("organization_id = ? AND project_id = ? AND id = ? AND updated_at = ? AND status = ? AND queue_status = ''", vol.OrganizationID, vol.ProjectID, ep.ID, ep.UpdatedAt, model.DramaEpisodeStatusDraft).
				Where("NOT EXISTS (?)", tx.Model(&model.DramaShot{}).Select("1").Where("organization_id = ? AND episode_id = ?", vol.OrganizationID, ep.ID)).
				Delete(&model.DramaEpisode{})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrWorkspaceVersionConflict
			}
			if err := replaceUserFileReferences(tx, vol.OrganizationID, "drama_episode", ep.ID, "de-"+ep.ID, nil, true, vol.UpdatedAt); err != nil {
				return err
			}
		}
		var conflicts int64
		if err := tx.Model(&model.DramaEpisode{}).Where("organization_id = ? AND project_id = ? AND episode_no >= ?", vol.OrganizationID, vol.ProjectID, episodes[0].EpisodeNo).Count(&conflicts).Error; err != nil {
			return err
		}
		if conflicts > 0 {
			return ErrWorkspaceVersionConflict
		}
		if len(assets) > 0 {
			if err := tx.CreateInBatches(&assets, 50).Error; err != nil {
				return err
			}
		}
		return tx.CreateInBatches(&episodes, 24).Error
	})
}

func EnqueueDramaEpisodes(organizationID, projectID string, episodeIDs []string, timestamp string) (int, error) {
	if len(episodeIDs) == 0 {
		return 0, nil
	}
	db, err := DB()
	if err != nil {
		return 0, err
	}
	count := 0
	err = transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		var maxOrder int
		_ = tx.Model(&model.DramaEpisode{}).
			Select("coalesce(max(queue_order), 0)").
			Where("organization_id = ? AND project_id = ?", organizationID, projectID).
			Scan(&maxOrder).Error
		order := maxOrder
		for _, id := range episodeIDs {
			var ep model.DramaEpisode
			if err := tx.Where("organization_id = ? AND project_id = ? AND id = ?", organizationID, projectID, id).First(&ep).Error; err != nil {
				continue
			}
			if ep.Status == model.DramaEpisodeStatusRunning {
				continue
			}
			order++
			if err := tx.Model(&model.DramaEpisode{}).
				Where("organization_id = ? AND id = ?", organizationID, ep.ID).
				Updates(map[string]any{"queue_status": "queued", "queue_order": order, "updated_at": timestamp}).Error; err != nil {
				return err
			}
			count++
		}
		return nil
	})
	return count, err
}

func SetProjectDramaQueueStatus(organizationID, projectID, fromStatus, toStatus, timestamp string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		q := tx.Model(&model.DramaEpisode{}).Where("organization_id = ? AND project_id = ?", organizationID, projectID)
		if fromStatus != "" {
			q = q.Where("queue_status = ?", fromStatus)
		} else {
			q = q.Where("queue_status <> ''")
		}
		updates := map[string]any{"queue_status": toStatus, "updated_at": timestamp}
		if toStatus == "" {
			updates["queue_order"] = 0
		}
		return q.Updates(updates).Error
	})
}

func NextQueuedDramaEpisodeForProject(organizationID, projectID string) (model.DramaEpisode, bool, error) {
	db, err := DB()
	if err != nil {
		return model.DramaEpisode{}, false, err
	}
	var runningCount int64
	if err := db.Model(&model.DramaEpisode{}).Where("organization_id = ? AND project_id = ? AND status = ?", organizationID, projectID, model.DramaEpisodeStatusRunning).Count(&runningCount).Error; err != nil {
		return model.DramaEpisode{}, false, err
	}
	if runningCount > 0 {
		return model.DramaEpisode{}, false, nil
	}
	var ep model.DramaEpisode
	err = db.Where("organization_id = ? AND project_id = ? AND queue_status = ?", organizationID, projectID, "queued").
		Order("queue_order asc, episode_no asc").First(&ep).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.DramaEpisode{}, false, nil
	}
	return ep, err == nil, err
}

func ListReadyQueuedDramaEpisodes(limit int) ([]model.DramaEpisode, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 20
	}
	var queued []model.DramaEpisode
	if err := db.Where("queue_status = ?", "queued").Order("queue_order asc, episode_no asc").Limit(limit * 4).Find(&queued).Error; err != nil {
		return nil, err
	}
	out := make([]model.DramaEpisode, 0, min(limit, len(queued)))
	seenProject := map[string]bool{}
	for _, ep := range queued {
		if seenProject[ep.ProjectID] {
			continue
		}
		seenProject[ep.ProjectID] = true
		var runningCnt int64
		if err := db.Model(&model.DramaEpisode{}).Where("organization_id = ? AND project_id = ? AND status = ?", ep.OrganizationID, ep.ProjectID, model.DramaEpisodeStatusRunning).Count(&runningCnt).Error; err != nil || runningCnt > 0 {
			continue
		}
		out = append(out, ep)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}
