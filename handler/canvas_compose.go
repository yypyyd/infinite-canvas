package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/yypyyd/infinite-canvas/service"
)

// ComposeCanvasVideo 提供给画布成片节点的「重新合片」按钮：按当前画布对应素材的最新 storageKey 直接重新渲染成片。
func ComposeCanvasVideo(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	var spec service.CanvasComposeSpec
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&spec); err != nil {
		Fail(w, "合片参数无效")
		return
	}
	if spec.CloudServerID != "" {
		jobID, err := service.StartCanvasComposeJob(user, spec)
		if err != nil {
			FailError(w, err)
			return
		}
		OK(w, map[string]any{"status": "running", "jobId": jobID})
		return
	}
	result, err := service.ComposeCanvasVideo(r.Context(), user, "", spec)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

// GetCanvasComposeJob 查询云端合片异步任务状态与结果。
func GetCanvasComposeJob(w http.ResponseWriter, r *http.Request, jobID string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		Fail(w, "合片任务无效")
		return
	}
	state, err := service.GetCanvasComposeJob(user, jobID)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, state)
}

// ExtractCanvasVideoFrame 提供给画布视频节点的「抽尾帧续拍」按钮：按 storageKey 抽帧并归档为图片。
func ExtractCanvasVideoFrame(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	var req struct {
		StorageKey string   `json:"storageKey"`
		Position   string   `json:"position"`
		Seconds    *float64 `json:"seconds"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil || req.StorageKey == "" {
		Fail(w, "抽帧参数无效")
		return
	}
	result, err := service.ExtractCanvasVideoFrame(r.Context(), user, service.NewFilmTaskID(), req.StorageKey, req.Position, req.Seconds)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}
