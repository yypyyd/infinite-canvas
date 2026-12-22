package dramatest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yypyyd/infinite-canvas/config"
	_ "github.com/yypyyd/infinite-canvas/handler"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
	"github.com/yypyyd/infinite-canvas/service"
)

// 真实代理与内存数据库，只替换上游文本模型。六章长卷按四批读取，在规划、精写各中断一次。
func TestDramaAdaptResumesFailedBatch(t *testing.T) {
	config.Cfg = config.Config{StorageDriver: "sqlite", DatabaseDSN: ":memory:", LocalStoragePath: t.TempDir()}
	db, err := repository.DB()
	if err != nil {
		t.Fatal(err)
	}
	user := model.User{ID: "author", Username: "author", AffCode: "author", OrganizationID: "publisher", Status: model.UserStatusActive, Role: model.UserRoleUser, Credits: 200}
	project := model.DramaProject{ID: "book", OrganizationID: "publisher", UserID: "author", TextModel: "writer"}
	vol := model.DramaVolume{ID: "volume", OrganizationID: "publisher", ProjectID: "book", VolumeNo: 1, Title: "试验卷", Status: "raw", UpdatedAt: "initial"}
	original := model.DramaEpisode{ID: "original", OrganizationID: "publisher", ProjectID: "book", UserID: "author", VolumeID: vol.ID, EpisodeNo: 1, Script: "旧稿", Status: model.DramaEpisodeStatusDraft, UpdatedAt: "original"}
	for _, row := range []any{
		&user, &project, &vol, &original,
		&model.Organization{ID: "publisher", Name: "publisher", Slug: "publisher", Status: "active"},
		&model.OrganizationMember{ID: "publisher-owner", UserID: user.ID, OrganizationID: user.OrganizationID, Role: model.OrganizationRoleOwner},
		&model.UserPreference{UserID: user.ID, Data: `{"aiConfig":{"textReasoningEffort":"xhigh","textMaxOutputTokens":"131072"}}`},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i, n := range []int{1084, 1199, 964, 4744, 5948, 5733} {
		ch := model.DramaSourceChapter{ID: fmt.Sprintf("c%d", i), ProjectID: project.ID, OrganizationID: user.OrganizationID, VolumeID: vol.ID, ChapterNo: i + 1, Content: strings.Repeat("文", n) + "章末", WordCount: n}
		if err := db.Create(&ch).Error; err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	calls := map[string]int{}
	modelServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Stream   bool
			Effort   string `json:"reasoning_effort"`
			Max      int    `json:"max_tokens"`
			Messages []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !req.Stream || req.Effort != "low" || req.Max > 8192 || r.Header.Get("Accept") != "text/event-stream" {
			t.Error("未采用流式、限定预算的编剧请求")
			w.WriteHeader(400)
			return
		}
		fields := strings.Split(r.Header.Get("Idempotency-Key"), ":")
		if len(fields) < 4 {
			t.Errorf("意外调用 %v", fields)
			w.WriteHeader(400)
			return
		}
		key := fields[0] + ":" + fields[2]
		mu.Lock()
		calls[key]++
		attempt := calls[key]
		mu.Unlock()
		var content string
		switch fields[0] {
		case "drama-beat":
			if fields[2] == "b0" && attempt == 1 {
				panic(http.ErrAbortHandler) // 模拟上游在返回首字节前断开连接。
			}
			if !strings.Contains(req.Messages[1].Content, "章末") {
				t.Error("缺少章末内容")
			}
			content = "节拍" + fields[2]
		case "drama-bp":
			if fields[2] == "b1" && attempt <= 3 {
				w.WriteHeader(524)
				fmt.Fprint(w, "error code: 524")
				return
			}
			nums := map[string][]int{"b0": {1, 2, 3}, "b1": {4}, "b2": {5}, "b3": {6}}[fields[2]]
			if fields[2] == "b2" && attempt == 1 {
				nums = []int{9}
			}
			plan, _ := json.Marshal(map[string]any{"volumeSummary": "分段前情", "episodes": []any{map[string]any{"chapterNos": nums, "title": fields[2], "beatOutline": "事件经过", "endingCliffhanger": "随后出发"}}})
			content = string(plan)
		case "drama-epw":
			if fields[2] == "1" && attempt <= 3 {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"半截剧本"}}]}`)
				return
			}
			content = "完整剧本" + fields[2]
		default:
			t.Errorf("意外生成请求 %s", fields[0])
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": content}}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
	}))
	defer modelServer.Close()
	settings := model.Settings{}
	settings.Public.ModelChannel.Models = []model.ModelDefinition{{ID: "writer", Name: "writer", Modality: "text", Enabled: true, Operations: []string{"completion"}}}
	settings.Public.ModelChannel.PricingRules = []model.PricingRule{{Model: "writer", Enabled: true, Modality: "text", Operation: "completion", Unit: "request", Credits: 1, BillingMode: "fixed"}}
	settings.Private.Channels = []model.ModelChannel{{ID: "fixture", Name: "fixture", BaseURL: modelServer.URL, APIKey: "fixture", Enabled: true, Weight: 1, Models: []model.ChannelModel{{Model: "writer", UpstreamModel: "writer", Modality: "text", Operations: []string{"completion"}}}}}
	if _, err := repository.SaveSettings(settings, "settings"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = repository.SaveSettings(model.Settings{}, "clear") })
	auth := model.PublicUser(user)
	for _, stage := range []string{"分集规划第 2/4 批", "剧本精写第 2/4 集", ""} {
		if _, err := service.StartDramaVolumeAdapt(auth, vol.ID, service.AdaptDramaVolumeInput{PaceMode: "fast", ReplaceUnstarted: true}); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			vol, _, err = repository.GetDramaVolume(user.OrganizationID, vol.ID)
			if err != nil {
				t.Fatal(err)
			}
			if vol.Status != "adapting" {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		detail, err := service.GetDramaProjectDetail(auth, project.ID)
		if err != nil {
			t.Fatal(err)
		}
		if stage != "" {
			if vol.Status != "failed" || !strings.Contains(vol.AdaptError, stage) || !detail.Volumes[0].CanResume || len(detail.Episodes) != 1 || detail.Episodes[0].Script != "旧稿" {
				t.Fatalf("失败进度或旧稿不符，预期 %s，实际 %s %s", stage, vol.Status, vol.AdaptError)
			}
			continue
		}
		if vol.Status != "adapted" || vol.AdaptCheckpoint != "" || len(detail.Episodes) != 4 {
			t.Fatalf("续写失败 %s %s", vol.Status, vol.AdaptError)
		}
		for i, ep := range detail.Episodes {
			if ep.EpisodeNo != i+1 || ep.Script != fmt.Sprintf("完整剧本%d", i) {
				t.Fatal("重复、缺集或保存了半截流")
			}
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 12 {
		t.Fatalf("调用范围错误 %v", calls)
	}
	for key, n := range calls {
		want := 1
		if key == "drama-bp:b1" || key == "drama-epw:1" {
			want = 4
		}
		if key == "drama-bp:b2" || key == "drama-beat:b0" {
			want = 2
		}
		if n != want {
			t.Fatalf("%s 预期 %d 次，实际 %d 次", key, want, n)
		}
	}
	saved, _, _ := repository.GetUserByID(user.ID)
	if saved.Credits != 188 {
		t.Fatalf("失败请求不应保留扣费，实际余额 %d", saved.Credits)
	}
	if service.UserTextModelSettings(user.ID).ReasoningEffort != "xhigh" {
		t.Fatal("编剧改动了用户全局配置")
	}
}
