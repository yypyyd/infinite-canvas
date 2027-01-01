package handler

import (
	"encoding/json"
	"net/http"

	"github.com/yypyyd/infinite-canvas/service"
)

func UserMCPServers(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	items, err := service.ListUserMCPServers(user)
	if err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, items)
}

func SaveUserMCPServer(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	var input service.SaveUserMCPServerInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		Fail(w, "请求格式不正确")
		return
	}
	item, err := service.SaveUserMCPServer(r.Context(), user, input)
	if err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, item)
}

func DeleteUserMCPServer(w http.ResponseWriter, r *http.Request, id string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	if err := service.DeleteUserMCPServer(user, id); err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, true)
}

func TestUserMCPServer(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	var input service.TestUserMCPServerInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		Fail(w, "请求格式不正确")
		return
	}
	result, err := service.TestUserMCPServer(r.Context(), user, input)
	if err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, result)
}

func RefreshUserMCPServer(w http.ResponseWriter, r *http.Request, id string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	item, err := service.RefreshUserMCPServer(r.Context(), user, id)
	if err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, item)
}

func UpdateUserMCPTools(w http.ResponseWriter, r *http.Request, id string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	var input service.UpdateUserMCPToolsInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		Fail(w, "请求格式不正确")
		return
	}
	item, err := service.UpdateUserMCPTools(r.Context(), user, id, input)
	if err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, item)
}
