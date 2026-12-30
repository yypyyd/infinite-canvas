package dramatest

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
	"github.com/yypyyd/infinite-canvas/service"
)

// 验证升级后的拆镜链路：成片规划秒数不被模型档位吞掉，景别/站位/表演/音效/节拍入库并完整送审场记，
// 且镜头与剧目 Patch 能正确持久化 TrimAuto / PaceStyle。
func TestDramaUpgradeScriptBreakdownAndShotPatch(t *testing.T) {
	config.Cfg = config.Config{StorageDriver: "sqlite", DatabaseDSN: ":memory:", LocalStoragePath: t.TempDir()}
	db, err := repository.DB()
	if err != nil {
		t.Fatal(err)
	}
	const orgID = "up-org"
	user := model.User{ID: "up-user", Username: "up-user", AffCode: "upaff", OrganizationID: orgID, Status: model.UserStatusActive, Role: model.UserRoleUser}
	proj := model.DramaProject{ID: "up-proj", OrganizationID: orgID, UserID: user.ID, Title: "升级契约剧", PaceStyle: "fast", VoiceMode: "native", TextModel: "up-writer", VideoModel: "up-video", AspectRatio: "9:16"}
	ep := model.DramaEpisode{ID: "up-ep", ProjectID: proj.ID, OrganizationID: orgID, UserID: user.ID, EpisodeNo: 1, Title: "雨夜破门", Script: "沈知夏推开门，暗器破空而至。她侧身避开，反手扣住刺客手腕。", HookNote: "结尾卡点：蒙面人摘下面具竟是旧友", Status: model.DramaEpisodeStatusDraft, PipelineRunID: "up-run-1"}
	for _, row := range []any{
		&user, &proj, &ep,
		&model.Organization{ID: orgID, Name: "升级组织", Slug: "up-org", Status: "active"},
		&model.OrganizationMember{ID: "up-m1", UserID: user.ID, OrganizationID: orgID, Role: model.OrganizationRoleOwner},
		&model.DramaAsset{ID: "up-c1", OrganizationID: orgID, ProjectID: proj.ID, Kind: model.DramaAssetKindCharacter, Name: "沈知夏", LockPrompt: "青衫高马尾"},
	} {
		if err := db.Where(row).FirstOrCreate(row).Error; err != nil {
			t.Fatal(err)
		}
	}

	planJSON := `{"summary":"雨夜破门","newAssets":[],"shots":[` +
		`{"title":"推门特写","shotSize":"特写","cameraAngle":"平视微仰","staging":"立于画面左侧面朝右","performance":"瞳孔微缩，咬肌紧绷","soundDesign":"密集雨声","beatTag":"开场冲突","durationSec":3,"dialogue":"你终于来了","dialogueMode":"onscreen","speakerName":"沈知夏","characterNames":["沈知夏"],"dialogueStartSec":0.3,"sceneName":"升级柴房","cameraMove":"缓慢推近","keyframePrompt":"手按门环特写起幅","visualPrompt":"门轴轻响，她抬眼","endState":"门开一线，眼神锁住门缝","lightingNote":"冷青雨夜微光","continueFromPrev":false},` +
		`{"title":"脚步插入","shotSize":"近景","cameraAngle":"俯拍15°","staging":"靴尖停在门槛外","performance":"重心下沉","soundDesign":"水花溅起","beatTag":"节奏过渡","durationSec":3,"dialogue":"","dialogueMode":"onscreen","dialogueStartSec":0,"sceneName":"升级柴房","cameraMove":"固定机位","keyframePrompt":"湿泥地靴尖特写","visualPrompt":"水花溅起后停步","endState":"脚步骤停","lightingNote":"冷青雨夜微光","continueFromPrev":false},` +
		`{"title":"暗器破空","shotSize":"中景","cameraAngle":"侧面平视","staging":"横移半步至画面右侧","performance":"眼风扫向暗处","soundDesign":"金属破风啸声","beatTag":"悬念收尾","durationSec":4,"dialogue":"就在推门那一瞬暗器破空而至","dialogueMode":"voiceover","speakerName":"沈知夏","characterNames":[],"dialogueStartSec":0.3,"sceneName":"升级柴房","cameraMove":"轻微横移","keyframePrompt":"侧影立于门内","visualPrompt":"寒光掠过她耳侧钉入木柱","endState":"暗器入木尾羽震颤","lightingNote":"冷青雨夜微光","continueFromPrev":false}` +
		`]}`

	origRequester := service.AgentAIRequester
	t.Cleanup(func() { service.AgentAIRequester = origRequester })
	sawReviewNewFields := false
	sawPaceAndScriptInParse := false
	service.AgentAIRequester = func(_ context.Context, _ model.AuthUser, path, _, requestID string, body []byte) []byte {
		if path != "/chat/completions" {
			return []byte(`{"code":1,"msg":"unexpected path"}`)
		}
		promptText := ""
		var reqPayload struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if json.Unmarshal(body, &reqPayload) == nil {
			parts := []string{}
			for _, m := range reqPayload.Messages {
				parts = append(parts, m.Content)
			}
			promptText = strings.Join(parts, "\n")
		}
		var content string
		switch {
		case strings.HasPrefix(requestID, "drama-parse:"):
			if strings.Contains(promptText, `"shotSize"`) && strings.Contains(promptText, "节奏档位：fast") && strings.Contains(promptText, "沈知夏推开门") {
				sawPaceAndScriptInParse = true
			}
			content = planJSON
		case strings.HasPrefix(requestID, "drama-review:"):
			sawReviewNewFields = strings.Contains(promptText, `"shotSize"`) && strings.Contains(promptText, `"staging"`) && strings.Contains(promptText, `"performance"`) && strings.Contains(promptText, `"soundDesign"`)
			content = `{"approved":true}`
		default:
			return []byte(`{"code":1,"msg":"unexpected request id"}`)
		}
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": content}}}})
		return out
	}

	auth := model.PublicUser(user)
	detail, err := service.ParseDramaEpisodeScript(context.Background(), auth, ep.ID, true)
	if err != nil {
		t.Fatalf("拆镜失败: %v", err)
	}
	if !sawPaceAndScriptInParse {
		t.Fatal("拆镜系统/用户提示词未包含新景别字段、节奏档位或本集剧本")
	}
	if !sawReviewNewFields {
		t.Fatal("送审场记的分镜 JSON 丢失了 shotSize/staging/performance/soundDesign 字段")
	}
	if len(detail.Shots) != 3 {
		t.Fatalf("期望 3 镜，实际 %d", len(detail.Shots))
	}
	s1, s2, s3 := detail.Shots[0], detail.Shots[1], detail.Shots[2]
	if s1.DurationSec != 3 || s2.DurationSec != 3 {
		t.Fatalf("fast 档位规划的 3 秒成片镜头不应被模型档位拖成 5/10 秒：got %d, %d", s1.DurationSec, s2.DurationSec)
	}
	if s1.ShotSize != "特写" || s1.CameraAngle != "平视微仰" || s1.Staging == "" || s1.Performance == "" || s1.SoundDesign != "密集雨声" || s1.BeatTag != "开场冲突" {
		t.Fatalf("镜头新导演字段未完整落库: %+v", s1)
	}
	if !s1.TrimAuto {
		t.Fatal("AI 拆镜分镜应默认开启自动出点 TrimAuto")
	}
	if s1.AudioMode != "native" {
		t.Fatalf("有台词出镜对白应优先原生口型音画（native），实际 %s", s1.AudioMode)
	}
	if s3.Dialogue != "就在推门那一瞬暗器破空而至" || s3.DurationSec < 4 {
		t.Fatalf("旁白台词与成片秒数异常: %+v", s3)
	}
	// 旁白人物不在 characterNames 中时不算出镜说话人（避免要求出镜口型）
	if s3.DialogueMode != "voiceover" {
		t.Fatalf("旁白 dialogueMode 应保持 voiceover: %s", s3.DialogueMode)
	}

	// Patch 测试：手动给出 TrimEndSec 自动关闭 TrimAuto，写入新字段；再开启 TrimAuto 恢复规划出点。
	newSS := "近景"
	newStaging := "退至廊柱旁侧身"
	manualEnd := 2.5
	patched, err := service.UpdateDramaShot(auth, s1.ID, service.SaveDramaShotInput{
		ShotSize: &newSS, Staging: &newStaging, TrimEndSec: &manualEnd,
	})
	if err != nil {
		t.Fatalf("镜头 Patch 失败: %v", err)
	}
	if patched.TrimAuto || patched.TrimEndSec == nil || *patched.TrimEndSec != 2.5 || patched.ShotSize != "近景" || patched.Staging != "退至廊柱旁侧身" {
		t.Fatalf("手动裁切与导演字段 Patch 结果不符合预期: trimAuto=%v end=%v ss=%s", patched.TrimAuto, patched.TrimEndSec, patched.ShotSize)
	}
	freshShot, ok, _ := repository.GetDramaShot(orgID, s1.ID)
	if !ok || freshShot.TrimAuto || freshShot.Staging != "退至廊柱旁侧身" {
		t.Fatalf("Patch 未持久化到数据库: %+v", freshShot)
	}
	autoFlag := true
	restored, err := service.UpdateDramaShot(auth, s1.ID, service.SaveDramaShotInput{TrimAuto: &autoFlag, ClearTrim: true})
	if err != nil || !restored.TrimAuto || restored.TrimEndSec == nil {
		t.Fatalf("恢复自动出点失败: trimAuto=%v end=%v err=%v", restored.TrimAuto, restored.TrimEndSec, err)
	}

	updatedProj, err := service.UpdateDramaProject(auth, proj.ID, service.SaveDramaProjectInput{PaceStyle: "standard"})
	if err != nil || updatedProj.PaceStyle != "standard" {
		t.Fatalf("剧目 PaceStyle 更新失败: %s err=%v", updatedProj.PaceStyle, err)
	}
}
