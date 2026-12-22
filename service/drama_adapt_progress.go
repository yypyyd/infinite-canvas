package service

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

// 只在服务端保存成功的小批次。成卷后通过同一事务清空，未完成的结果不进入分集目录。
type dramaAdaptProgress struct {
	Basis            string
	ReplaceUnstarted bool
	Beats            []string
	Plans            []volumeAdaptBlueprint
	Scripts          []string
}

func describeDramaAdapt(vol *model.DramaVolume) {
	if vol.Status == "adapting" && dramaTimestampOlderThan(vol.UpdatedAt, 10*time.Minute) {
		if _, active := dramaVolumeAdapting.Load(vol.ID); !active {
			vol.Status = "failed"
			vol.AdaptError = "后台编剧已中断，请重试"
		}
	}
	if vol.Status == "failed" && vol.AdaptCheckpoint != "" {
		var state struct{ ReplaceUnstarted bool }
		if json.Unmarshal([]byte(vol.AdaptCheckpoint), &state) == nil {
			vol.CanResume = true
			vol.ResumeReplaceUnstarted = &state.ReplaceUnstarted
		}
	}
}

func dramaAdaptBasis(userID, textModel string, p model.DramaProject, vol model.DramaVolume, chapters []model.DramaSourceChapter, firstEpisode int, replace bool) string {
	h := sha256.New()
	enc := json.NewEncoder(h)
	_ = enc.Encode([]any{userID, textModel, p.Title, p.StylePrompt, p.WorldSummary, vol.ID, vol.Title, vol.Outline, vol.Highlights, vol.PaceMode, firstEpisode, replace})
	for _, c := range chapters {
		_ = enc.Encode([]any{c.ChapterNo, c.Title, c.Content, c.WordCount})
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func (p *dramaAdaptProgress) save(v model.DramaVolume, msg string) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return repository.UpdateDramaAdapt(v.OrganizationID, v.ID, v.AdaptRunID, map[string]any{
		"adapt_checkpoint": string(data), "adapt_message": msg, "updated_at": now(),
	})
}

func dramaDraftTargets(vol model.DramaVolume, existing []model.DramaEpisode, replace bool) ([]model.DramaEpisode, int) {
	var drafts []model.DramaEpisode
	next := 1
	for _, ep := range existing {
		empty := len(existing) == 1 && ep.VolumeID == "" && strings.TrimSpace(ep.Script) == ""
		if (empty || replace && ep.VolumeID == vol.ID) && ep.Status == model.DramaEpisodeStatusDraft && ep.ShotCount == 0 && ep.QueueStatus == "" {
			drafts = append(drafts, ep)
			continue
		}
		next = max(next, ep.EpisodeNo+1)
	}
	return drafts, next
}

// 规划时只要求当前批次的分集，保留前一批的收尾和下一批的剧情，避免长卷单次生成整份大纲。
func dramaPlanScope(batches []chapterBatch, index, groups int) []model.DramaSourceChapter {
	var chapters []model.DramaSourceChapter
	for _, batch := range batches[index*len(batches)/groups : (index+1)*len(batches)/groups] {
		chapters = append(chapters, batch.Chapters...)
	}
	return chapters
}

func checkDramaPlanScope(bp volumeAdaptBlueprint, batch []model.DramaSourceChapter, limit int) error {
	if len(bp.Episodes) == 0 || len(bp.Episodes) > limit {
		return safeMessageError{message: "规划集数超出本批范围"}
	}
	covered := map[int]bool{}
	for _, ch := range batch {
		covered[ch.ChapterNo] = false
	}
	last := 0
	for _, ep := range bp.Episodes {
		if len(ep.ChapterNos) == 0 || strings.TrimSpace(ep.BeatOutline) == "" {
			return safeMessageError{message: "分集缺少对应章节或核心情节"}
		}
		for _, n := range ep.ChapterNos {
			if _, ok := covered[n]; !ok || n < last {
				return safeMessageError{message: "规划引用了范围外或顺序倒退的章节"}
			}
			covered[n] = true
			last = n
		}
	}
	for _, c := range batch {
		if !covered[c.ChapterNo] {
			return safeMessageError{message: fmt.Sprintf("规划遗漏原著第 %d 章", c.ChapterNo)}
		}
	}
	return nil
}
