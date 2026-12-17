package service

import (
	"embed"
	"encoding/json"
	"strings"
)

//go:embed agent_skills/*.md agent_skills/models/*.md
var agentSkillFiles embed.FS

type agentSkill struct {
	ID          string
	Title       string
	Description string
}

// agentSkills 是模型可读取的专业方法论；读取时会附带 creative-core 通用规范。
var agentSkills = []agentSkill{
	{ID: "one-shot-film", Title: "一句话成片", Description: "从一句话或创意出发，完整执行剧本分镜、视觉定妆、分镜视频、配音与 FFmpeg 合成成片 MP4"},
	{ID: "storyboard-grid", Title: "分镜九宫格出片", Description: "一页四宫格/六宫格/九宫格分镜故事板定全片，确认后切格出视频并合成成片"},
	{ID: "ecommerce-video", Title: "商品爆款短视频", Description: "基于商品图与商品事实表，策划产品大片、UGC 种草或拆解展示短视频并合成成片"},
	{ID: "video-direction", Title: "镜头语言与编导", Description: "单段视频提示词、景别运镜、动作顺接抽尾帧、对白时长核算与验收返工"},
	{ID: "product-image", Title: "电商商品图", Description: "商品主图、白底图、场景图、卖点图、细节图和风格统一的全套商拍图"},
	{ID: "poster-design", Title: "海报与详情页", Description: "活动海报、banner、社媒封面、详情页模块与文案层级"},
	{ID: "canvas-workflow", Title: "画布工作流", Description: "四列生产泳道排布、可复用配置节点、批量搭建与连线"},
}

type AgentToolSkill struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content,omitempty"`
}

func agentSkillFor(id string) (agentSkill, bool) {
	for _, skill := range agentSkills {
		if skill.ID == id {
			return skill, true
		}
	}
	return agentSkill{}, false
}

func agentSkillIDs() []string {
	ids := make([]string, 0, len(agentSkills))
	for _, skill := range agentSkills {
		ids = append(ids, skill.ID)
	}
	return ids
}

func agentSkillContent(id string) (string, error) {
	body, err := agentSkillFiles.ReadFile("agent_skills/" + id + ".md")
	if err != nil {
		return "", err
	}
	core, err := agentSkillFiles.ReadFile("agent_skills/creative-core.md")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(body)) + "\n\n" + strings.TrimSpace(string(core)), nil
}

func agentSkillRoutingPrompt() string {
	lines := make([]string, 0, len(agentSkills))
	for _, skill := range agentSkills {
		lines = append(lines, "- "+skill.ID+"（"+skill.Title+"）："+skill.Description)
	}
	return strings.Join(lines, "\n")
}

// agentActiveModelRecipes 按画布当前默认模型（及选中配置节点所用模型）自动注入对应实测提示词配方，避免无关模型占上下文。
func agentActiveModelRecipes(rawCanvasContext string) string {
	var canvas AgentCanvasContext
	if json.Unmarshal([]byte(rawCanvasContext), &canvas) != nil {
		return ""
	}
	candidates := []string{canvas.Defaults["videoModel"], canvas.Defaults["imageModel"]}
	selected := stringSet(canvas.SelectedNodeIDs)
	for _, node := range canvas.Nodes {
		if node.Type == "config" && node.Settings != nil && node.Settings.Model != "" {
			_, isSelected := selected[node.ID]
			if len(selected) == 0 || isSelected {
				candidates = append(candidates, node.Settings.Model)
			}
		}
	}
	seen := map[string]bool{}
	parts := []string{}
	add := func(file string) {
		if seen[file] {
			return
		}
		data, err := agentSkillFiles.ReadFile("agent_skills/models/" + file)
		if err != nil {
			return
		}
		seen[file] = true
		parts = append(parts, strings.TrimSpace(string(data)))
	}
	for _, modelID := range candidates {
		lower := strings.ToLower(strings.TrimSpace(modelID))
		switch {
		case lower == "":
		case strings.Contains(lower, "kling"):
			add("kling-4.0.md")
		case strings.Contains(lower, "seedance"):
			add("seedance-2.0.md")
		case strings.Contains(lower, "muse") && strings.Contains(lower, "video"):
			add("muse-video.md")
		case strings.Contains(lower, "gpt-image"):
			add("gpt-image.md")
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "## 当前激活模型提示词配方（生成媒体时必须遵循）\n\n" + strings.Join(parts, "\n\n")
}
