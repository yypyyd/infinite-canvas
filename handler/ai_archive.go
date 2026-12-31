package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/service"
)

// releasePoolImageArtifact is replaceable in tests.
var releasePoolImageArtifact = func(ctx context.Context, requestID string) error {
	if module := gateway.Current(); module != nil {
		return module.ReleaseImageArtifact(ctx, requestID)
	}
	return nil
}

func releaseArchivedPoolImage(ctx context.Context, task model.GenerationTask) {
	if !service.IsBuiltinPoolTask(task) || strings.TrimSpace(task.RequestID) == "" {
		return
	}
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := releasePoolImageArtifact(releaseCtx, task.RequestID); err != nil {
		log.Printf("AI image archive: release pool copy failed task=%s err=%v", task.ID, err)
	}
}

func archiveImageGenerationResponseWithOptions(ctx context.Context, user model.AuthUser, task model.GenerationTask, body []byte, responseFormat, authorization string) ([]byte, []string) {
	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil {
		return body, nil
	}
	items, ok := payload["data"].([]any)
	if !ok {
		return body, nil
	}
	type archivedSlot struct {
		storageKey  string
		transformed bool
	}
	slots := make([]archivedSlot, len(items))
	if len(items) <= 1 {
		for index, raw := range items {
			item, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			slots[index] = archiveSingleImageItem(ctx, user, task, index, item, responseFormat, authorization)
		}
	} else {
		sem := make(chan struct{}, min(len(items), 4))
		var wg sync.WaitGroup
		for index, raw := range items {
			item, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			wg.Add(1)
			go func(idx int, entry map[string]any) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				slots[idx] = archiveSingleImageItem(ctx, user, task, idx, entry, responseFormat, authorization)
			}(index, item)
		}
		wg.Wait()
	}
	storageKeys := make([]string, 0, len(items))
	transformed := false
	for _, slot := range slots {
		if slot.transformed {
			transformed = true
		}
		if slot.storageKey != "" {
			storageKeys = append(storageKeys, slot.storageKey)
		}
	}
	if !transformed && len(storageKeys) == 0 {
		return body, nil
	}
	if len(storageKeys) > 0 && len(storageKeys) == len(items) {
		releaseArchivedPoolImage(ctx, task)
	}
	archived, err := json.Marshal(payload)
	if err != nil {
		return body, nil
	}
	return archived, storageKeys
}

func archiveSingleImageItem(ctx context.Context, user model.AuthUser, task model.GenerationTask, index int, item map[string]any, responseFormat, authorization string) struct {
	storageKey  string
	transformed bool
} {
	var out struct {
		storageKey  string
		transformed bool
	}
	data, mimeType, err := generatedImageBytesWithAuthorization(ctx, item, authorization)
	if err != nil {
		log.Printf("AI image archive read failed: task=%s index=%d err=%v", task.ID, index+1, err)
		return out
	}
	if strings.EqualFold(strings.TrimSpace(responseFormat), "b64_json") {
		item["b64_json"] = base64.StdEncoding.EncodeToString(data)
		delete(item, "url")
		out.transformed = true
	}
	file, err := service.ArchiveGeneratedFile(ctx, user, task.ID, "image", index+1, mimeType, int64(len(data)), bytes.NewReader(data))
	if err != nil {
		log.Printf("AI image archive save failed: task=%s index=%d err=%v", task.ID, index+1, err)
		return out
	}
	item["storage_key"], item["mime_type"], item["bytes"] = file.StorageKey, file.MimeType, file.Size
	archivedURL, _ := service.UserWorkspaceFileURL(user, file.StorageKey, "")
	setArchivedImageDelivery(item, data, responseFormat, archivedURL)
	out.storageKey = file.StorageKey
	return out
}

func setArchivedImageDelivery(item map[string]any, data []byte, responseFormat, archivedURL string) {
	if strings.EqualFold(strings.TrimSpace(responseFormat), "b64_json") || archivedURL == "" {
		if encoded, _ := item["b64_json"].(string); strings.TrimSpace(encoded) == "" {
			item["b64_json"] = base64.StdEncoding.EncodeToString(data)
		}
		delete(item, "url")
		return
	}
	item["url"] = archivedURL
	delete(item, "b64_json")
}

func generatedArchiveContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(parent), 15*time.Minute)
}

func generatedImageBytesWithAuthorization(ctx context.Context, item map[string]any, authorization string) ([]byte, string, error) {
	if encoded, _ := item["b64_json"].(string); strings.TrimSpace(encoded) != "" {
		mimeType := "image/png"
		if comma := strings.Index(encoded, ","); comma >= 0 && strings.Contains(strings.ToLower(encoded[:comma]), "base64") {
			if prefix := strings.TrimPrefix(encoded[:comma], "data:"); strings.HasPrefix(prefix, "image/") {
				mimeType = strings.TrimSuffix(prefix, ";base64")
			}
			encoded = encoded[comma+1:]
		}
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(data) == 0 {
			return nil, "", errors.New("generated image base64 is invalid")
		}
		if detected := http.DetectContentType(data); strings.HasPrefix(detected, "image/") {
			mimeType = detected
		}
		return data, mimeType, nil
	}
	if rawURL, _ := item["url"].(string); strings.TrimSpace(rawURL) != "" {
		return service.ReadGeneratedURLWithAuthorization(ctx, rawURL, "image", authorization)
	}
	return nil, "", errors.New("generated image is missing")
}

func archivedVideoStatusBody(task model.GenerationTask) []byte {
	return archivedVideoStatusBodyWithFallback(task, nil)
}

func archivedVideoStatusBodyWithFallback(task model.GenerationTask, fallbackBody []byte) []byte {
	if len(task.StorageKeys) == 0 {
		return fallbackBody
	}
	if result := []byte(task.ResultJSON); json.Valid(result) && videoGenerationsStatusPayload(result) == "completed" {
		return attachVideoStorage(result, task.StorageKeys[0], "", 0)
	}
	if len(fallbackBody) > 0 && json.Valid(fallbackBody) {
		return attachVideoStorage(fallbackBody, task.StorageKeys[0], "", 0)
	}
	return attachVideoStorage(videoStatusBaseBody(task), task.StorageKeys[0], "", 0)
}

func videoStatusBaseBody(task model.GenerationTask) []byte {
	if raw := []byte(task.ResultJSON); json.Valid(raw) {
		return raw
	}
	body, _ := json.Marshal(map[string]any{
		"id":     task.UpstreamTaskID,
		"object": "video",
		"model":  task.Model,
		"status": "in_progress",
	})
	return body
}

func markVideoStatusInProgress(body []byte) []byte {
	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil || payload == nil {
		return body
	}
	target := payload
	if data, ok := payload["data"].(map[string]any); ok {
		target = data
	}
	target["status"] = "in_progress"
	if _, hasDone := target["done"]; hasDone {
		target["done"] = false
	}
	if _, hasProgress := target["progress"]; hasProgress {
		target["progress"] = 95
	}
	if _, hasCompletedAt := target["completed_at"]; hasCompletedAt {
		target["completed_at"] = nil
	}
	delete(target, "storage_key")
	result, err := json.Marshal(payload)
	if err != nil {
		return body
	}
	return result
}

func failedVideoMessage(task model.GenerationTask) string {
	if message := strings.TrimSpace(task.ErrorMessage); message != "" {
		return message
	}
	return "视频生成失败"
}

func writeVideoStatusJSON(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Add("Vary", "Cookie")
	w.Header().Add("Vary", "Authorization")
	w.Header().Add("Vary", "X-Organization-ID")
	_, _ = w.Write(body)
}

func writeFailedVideoTaskResponse(w http.ResponseWriter, task model.GenerationTask) {
	body, _ := json.Marshal(map[string]any{
		"id":     task.UpstreamTaskID,
		"object": "video",
		"model":  task.Model,
		"status": "failed",
		"error":  map[string]any{"message": failedVideoMessage(task)},
	})
	writeVideoStatusJSON(w, body)
}

func writeVideoArchivingResponse(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "3")
	if isOpenAIResponse(w) {
		writeOpenAIError(w, http.StatusServiceUnavailable, "视频正在归档中，请稍后重试", "api_error", "video_archiving", nil)
		return
	}
	FailStatus(w, http.StatusServiceUnavailable, "视频正在归档中，请稍后重试")
}

func attachVideoStorage(body []byte, storageKey, mimeType string, size int64) []byte {
	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil {
		return body
	}
	target := payload
	if data, ok := payload["data"].(map[string]any); ok {
		target = data
	}
	target["status"] = "completed"
	target["storage_key"] = storageKey
	if mimeType != "" {
		target["mime_type"] = mimeType
	}
	if size > 0 {
		target["bytes"] = size
	}
	result, err := json.Marshal(payload)
	if err != nil {
		return body
	}
	return result
}

func proxyArchivedGenerationContent(w http.ResponseWriter, r *http.Request, user model.AuthUser, storageKey string) bool {
	// Fast path: serve locally archived media straight from disk via http.ServeContent
	// (native Range 206 + zero-copy), avoiding a self-loopback HTTP round-trip.
	if localFile, item, exists := service.OpenLocalUserWorkspaceFile(user, storageKey); exists {
		defer localFile.Close()
		if info, err := localFile.Stat(); err == nil && !info.IsDir() {
			w.Header().Set("X-Storage-Key", storageKey)
			if item.MimeType != "" {
				w.Header().Set("Content-Type", item.MimeType)
			}
			setPrivateMediaCache(w, mediaCacheSeconds)
			http.ServeContent(w, r, item.StorageKey, info.ModTime(), localFile)
			return true
		}
	}
	fileURL, ok := service.UserWorkspaceFileURL(user, storageKey, "")
	if !ok {
		return false
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, fileURL, nil)
	if err != nil {
		return false
	}
	if byteRange := r.Header.Get("Range"); byteRange != "" {
		request.Header.Set("Range", byteRange)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return false
	}
	w.Header().Set("X-Storage-Key", storageKey)
	for key, values := range response.Header {
		if strings.EqualFold(key, "Content-Length") ||
			strings.EqualFold(key, "Cache-Control") ||
			strings.EqualFold(key, "Vary") ||
			strings.EqualFold(key, "Pragma") ||
			strings.EqualFold(key, "Expires") {
			continue
		}
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	setPrivateMediaCache(w, mediaCacheSeconds)
	w.WriteHeader(response.StatusCode)
	_, _ = io.Copy(w, response.Body)
	return true
}
