package handler

import (
	"encoding/json"
	"net/http"

	"github.com/yypyyd/infinite-canvas/service"
)

func UserTextProviders(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	items, err := service.ListUserTextProviders(user)
	if err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, items)
}

func SaveUserTextProvider(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	var input service.SaveUserTextProviderInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		Fail(w, "请求格式不正确")
		return
	}
	item, err := service.SaveUserTextProvider(r.Context(), user, input)
	if err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, item)
}

func DeleteUserTextProvider(w http.ResponseWriter, r *http.Request, id string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	if err := service.DeleteUserTextProvider(user, id); err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, true)
}

func TestUserTextProvider(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var input service.TestUserTextProviderInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		Fail(w, "请求格式不正确")
		return
	}
	result, err := service.TestUserTextProvider(r.Context(), user, input)
	if err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, result)
}
