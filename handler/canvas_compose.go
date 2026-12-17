package handler

import (
	"encoding/json"
	"net/http"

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
	result, err := service.ComposeCanvasVideo(r.Context(), user, "", spec)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}
