package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

type DramaCanvasCandidate struct {
	NodeID     string `json:"nodeId"`
	Title      string `json:"title"`
	Type       string `json:"type"`
	StorageKey string `json:"storageKey"`
}

type DramaSendToCanvasResult struct {
	CanvasProjectID string `json:"canvasProjectId"`
}

// SendDramaShotToCanvas 把单镜的剧本、角色/场景设定母图、首帧、当前视频与预填视频配置节点一键铺入无限画布，方便自由精修。
func SendDramaShotToCanvas(user model.AuthUser, shotID string) (DramaSendToCanvasResult, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return DramaSendToCanvasResult{}, err
	}
	shot, ok, err := repository.GetDramaShot(user.OrganizationID, strings.TrimSpace(shotID))
	if err != nil || !ok {
		return DramaSendToCanvasResult{}, safeMessageError{message: "分镜不存在"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, shot.ProjectID)
	if err != nil || !ok {
		return DramaSendToCanvasResult{}, safeMessageError{message: "剧目不存在"}
	}
	// Reuse linked canvas project if it still exists
	if shot.CanvasProjectID != "" {
		if _, found, _ := repository.GetUserProjectByID(user.OrganizationID, shot.CanvasProjectID); found {
			return DramaSendToCanvasResult{CanvasProjectID: shot.CanvasProjectID}, nil
		}
	}
	assetsMap, err := loadDramaAssetsMap(user.OrganizationID, project.ID)
	if err != nil {
		return DramaSendToCanvasResult{}, err
	}
	models, _ := resolveDramaModels(user, project)
	videoModel := firstPricingNonEmpty(shot.VideoModel, models.VideoModel)
	isPortrait := project.AspectRatio == "9:16" || project.AspectRatio == "3:4"
	imgW, imgH := 384, 216
	vidW, vidH := 420, 236
	if isPortrait {
		imgW, imgH = 240, 426
		vidW, vidH = 260, 462
	}

	nodes := []map[string]any{}
	connections := []map[string]any{}
	addConn := func(fromID, toID string) {
		connections = append(connections, map[string]any{
			"id":         newID("conn"),
			"fromNodeId": fromID,
			"toNodeId":   toID,
		})
	}

	// Column 1: Script text + Character/Scene mother images
	scriptNodeID := newID("node")
	scriptContent := fmt.Sprintf("【%s · %s】\n画风：%s\n运镜：%s\n画面动作：%s\n台词：%s",
		project.Title, shot.Title, project.StylePrompt, shot.CameraMove, shot.VisualPrompt, shot.Dialogue)
	nodes = append(nodes, map[string]any{
		"id":       scriptNodeID,
		"type":     "text",
		"title":    shot.Title + " · 分镜剧本",
		"position": map[string]any{"x": 80, "y": 80},
		"width":    340,
		"height":   240,
		"metadata": map[string]any{"content": scriptContent, "status": "success"},
	})

	col1Y := 360
	assetNodeIDs := []string{}
	addAssetNode := func(a model.DramaAsset, label string) {
		if a.ImageStorageKey == "" {
			return
		}
		nid := newID("node")
		w, h := 260, 340
		if a.Kind == model.DramaAssetKindScene {
			w, h = imgW, imgH
		}
		nodes = append(nodes, map[string]any{
			"id":       nid,
			"type":     "image",
			"title":    label + " · " + a.Name,
			"position": map[string]any{"x": 80, "y": col1Y},
			"width":    w,
			"height":   h,
			"metadata": map[string]any{
				"storageKey": a.ImageStorageKey,
				"prompt":     a.LockPrompt,
				"status":     "success",
			},
		})
		col1Y += h + 36
		assetNodeIDs = append(assetNodeIDs, nid)
	}
	for _, cid := range shot.CharacterAssetIDs {
		if a, ok := assetsMap[cid]; ok {
			addAssetNode(a, "角色")
		}
	}
	if a, ok := assetsMap[shot.SceneAssetID]; ok {
		addAssetNode(a, "场景")
	}

	// Column 2: Keyframe image
	kfNodeID := ""
	if shot.KeyframeStorageKey != "" {
		kfNodeID = newID("node")
		nodes = append(nodes, map[string]any{
			"id":       kfNodeID,
			"type":     "image",
			"title":    shot.Title + " · 首帧",
			"position": map[string]any{"x": 520, "y": 80},
			"width":    imgW,
			"height":   imgH,
			"metadata": map[string]any{
				"storageKey": shot.KeyframeStorageKey,
				"prompt":     shot.VisualPrompt,
				"status":     "success",
			},
		})
		addConn(scriptNodeID, kfNodeID)
		for _, aid := range assetNodeIDs {
			addConn(aid, kfNodeID)
		}
	}

	// Column 3: Ready-to-run Video Config node + Current Video node
	cfgNodeID := newID("node")
	imgRefs := collectDramaShotImageRefs(shot, assetsMap, true, 4)
	compiled := compileDramaVideoPrompt(project, shot, videoModel, assetsMap, imgRefs, nil, shot.DurationSec, firstPricingNonEmpty(shot.AudioMode, project.VoiceMode, "native") == "native")
	nodes = append(nodes, map[string]any{
		"id":       cfgNodeID,
		"type":     "config",
		"title":    shot.Title + " · 视频精修配置",
		"position": map[string]any{"x": 920, "y": 80},
		"width":    360,
		"height":   260,
		"metadata": map[string]any{
			"generationMode": "video",
			"model":          videoModel,
			"size":           project.AspectRatio,
			"vquality":       strings.TrimSuffix(project.Resolution, "p"),
			"seconds":        fmt.Sprintf("%d", max(shot.DurationSec, 5)),
			"generateAudio":  fmt.Sprintf("%v", firstPricingNonEmpty(shot.AudioMode, project.VoiceMode, "native") == "native"),
			"prompt":         compiled,
			"status":         "idle",
		},
	})
	if kfNodeID != "" {
		addConn(kfNodeID, cfgNodeID)
	}
	for _, aid := range assetNodeIDs {
		addConn(aid, cfgNodeID)
	}

	if shot.VideoStorageKey != "" {
		vidNodeID := newID("node")
		nodes = append(nodes, map[string]any{
			"id":       vidNodeID,
			"type":     "video",
			"title":    shot.Title + " · 当前视频",
			"position": map[string]any{"x": 1360, "y": 80},
			"width":    vidW,
			"height":   vidH,
			"metadata": map[string]any{
				"storageKey": shot.VideoStorageKey,
				"durationMs": shot.VideoDurationMS,
				"prompt":     compiled,
				"status":     "success",
			},
		})
		addConn(cfgNodeID, vidNodeID)
	}

	if shot.AudioStorageKey != "" {
		audNodeID := newID("node")
		nodes = append(nodes, map[string]any{
			"id":       audNodeID,
			"type":     "audio",
			"title":    shot.Title + " · 角色配音",
			"position": map[string]any{"x": 920, "y": 380},
			"width":    320,
			"height":   120,
			"metadata": map[string]any{
				"storageKey": shot.AudioStorageKey,
				"durationMs": shot.AudioDurationMS,
				"status":     "success",
			},
		})
	}

	timestamp := now()
	canvasID := newID("drama-canvas")
	canvasDoc := map[string]any{
		"id":             canvasID,
		"title":          fmt.Sprintf("漫剧精修 · %s · %s", project.Title, shot.Title),
		"createdAt":      timestamp,
		"updatedAt":      timestamp,
		"nodes":          nodes,
		"connections":    connections,
		"chatSessions":   []any{},
		"activeChatId":   nil,
		"backgroundMode": "lines",
		"showImageInfo":  false,
		"viewport":       map[string]any{"x": 40, "y": 40, "k": 0.8},
	}
	encoded, err := json.Marshal(canvasDoc)
	if err != nil {
		return DramaSendToCanvasResult{}, err
	}
	_, err = ApplyUserWorkspaceChanges(user, WorkspaceChangeRequest{
		Changes: []WorkspaceChangeInput{{
			Domain:   "canvas_project",
			ObjectID: canvasID,
			Data:     encoded,
			Deleted:  false,
			Version:  0,
		}},
	})
	if err != nil {
		return DramaSendToCanvasResult{}, err
	}
	shot.CanvasProjectID = canvasID
	shot.UpdatedAt = timestamp
	if err := repository.SaveDramaShot(shot, timestamp); err != nil {
		return DramaSendToCanvasResult{}, err
	}
	return DramaSendToCanvasResult{CanvasProjectID: canvasID}, nil
}

// SyncDramaShotFromCanvas 从关联的无限画布中读取最新精修视频（或指定 storageKey）回写为该分镜的新 Take 并设为当前采用版本。
func SyncDramaShotFromCanvas(ctx context.Context, user model.AuthUser, shotID, storageKey string) (model.DramaShot, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaShot{}, err
	}
	shot, ok, err := repository.GetDramaShot(user.OrganizationID, strings.TrimSpace(shotID))
	if err != nil || !ok {
		return model.DramaShot{}, safeMessageError{message: "分镜不存在"}
	}
	if shot.CanvasProjectID == "" {
		return shot, safeMessageError{message: "该分镜尚未发送到无限画布"}
	}
	canvasProject, found, err := repository.GetUserProjectByID(user.OrganizationID, shot.CanvasProjectID)
	if err != nil || !found {
		return shot, safeMessageError{message: "关联的画布项目已不存在"}
	}
	var doc struct {
		Nodes []struct {
			ID       string `json:"id"`
			Type     string `json:"type"`
			Title    string `json:"title"`
			Metadata struct {
				StorageKey string `json:"storageKey"`
				DurationMS int    `json:"durationMs"`
				Model      string `json:"model"`
				Prompt     string `json:"prompt"`
				Status     string `json:"status"`
			} `json:"metadata"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal([]byte(canvasProject.Data), &doc); err != nil {
		return shot, safeMessageError{message: "画布数据解析失败"}
	}

	targetKey := strings.TrimSpace(storageKey)
	var pickedKey, pickedModel, pickedPrompt string
	var pickedDurMS int
	if targetKey != "" {
		for _, n := range doc.Nodes {
			if n.Type == "video" && n.Metadata.StorageKey == targetKey {
				pickedKey, pickedModel, pickedPrompt, pickedDurMS = n.Metadata.StorageKey, n.Metadata.Model, n.Metadata.Prompt, n.Metadata.DurationMS
				break
			}
		}
	} else {
		// Prefer the latest video node whose storageKey differs from current shot video; otherwise latest video node
		for i := len(doc.Nodes) - 1; i >= 0; i-- {
			n := doc.Nodes[i]
			if n.Type != "video" || strings.TrimSpace(n.Metadata.StorageKey) == "" || n.Metadata.Status == "loading" || n.Metadata.Status == "error" {
				continue
			}
			if n.Metadata.StorageKey != shot.VideoStorageKey {
				pickedKey, pickedModel, pickedPrompt, pickedDurMS = n.Metadata.StorageKey, n.Metadata.Model, n.Metadata.Prompt, n.Metadata.DurationMS
				break
			}
			if pickedKey == "" {
				pickedKey, pickedModel, pickedPrompt, pickedDurMS = n.Metadata.StorageKey, n.Metadata.Model, n.Metadata.Prompt, n.Metadata.DurationMS
			}
		}
	}
	if pickedKey == "" {
		return shot, safeMessageError{message: "画布中还没有可回写的已生成视频节点，请先在画布生成新视频并保存"}
	}
	if pickedDurMS <= 0 {
		if src, srcErr := agentMediaReadableSource(user.OrganizationID, pickedKey); srcErr == nil {
			if info, probeErr := probeFFmpegMedia(ctx, src); probeErr == nil && info.duration > 0 {
				pickedDurMS = int(math.Round(info.duration * 1000))
			}
		}
	}
	timestamp := now()
	take := model.DramaShotTake{
		ID:             newID("drt"),
		OrganizationID: user.OrganizationID,
		ProjectID:      shot.ProjectID,
		EpisodeID:      shot.EpisodeID,
		ShotID:         shot.ID,
		Kind:           "video",
		Model:          firstPricingNonEmpty(pickedModel, "canvas-refined"),
		CompiledPrompt: pickedPrompt,
		StorageKey:     pickedKey,
		DurationMS:     pickedDurMS,
		Status:         "success",
		Source:         "canvas",
		CreatedAt:      timestamp,
	}
	shot.SelectedTakeID = take.ID
	shot.VideoStorageKey = pickedKey
	shot.VideoDurationMS = pickedDurMS
	shot.TrimStartSec, shot.TrimEndSec = nil, nil
	clearDramaInspection(&shot, true)
	shot.Status = "ready"
	shot.ErrorMessage = ""
	shot.UpdatedAt = timestamp
	if err := repository.SaveDramaShotTake(take, &shot, timestamp); err != nil {
		return shot, err
	}
	refreshed, _, _ := repository.GetDramaShot(user.OrganizationID, shot.ID)
	return refreshed, nil
}
