package service

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/internal/errtext"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

const (
	UserTextModelPrefix       = "byok:"
	userTextProviderMaxCount  = 20
	userTextProviderMaxModels = 50
	userTextProviderKeyPrefix = "v1:"
)

var (
	userTextProviderBlockedPrefixes = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("100::/64"),
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("64:ff9b::/96"),
		netip.MustParsePrefix("64:ff9b:1::/48"),
	}
	userTextProviderProxyClient = NewUserTextProviderHTTPClient(5 * time.Minute)
)

type SaveUserTextProviderInput struct {
	ID       string   `json:"id"`
	Modality string   `json:"modality"`
	Name     string   `json:"name"`
	BaseURL  string   `json:"baseUrl"`
	APIKey   string   `json:"apiKey"`
	Models   []string `json:"models"`
	Enabled  *bool    `json:"enabled"`
}

type TestUserTextProviderInput struct {
	ID       string `json:"id"`
	Modality string `json:"modality"`
	BaseURL  string `json:"baseUrl"`
	APIKey   string `json:"apiKey"`
	Model    string `json:"model"`
}

type TestUserTextProviderResult struct {
	OK        bool     `json:"ok"`
	LatencyMs int64    `json:"latencyMs"`
	Models    []string `json:"models"`
	Message   string   `json:"message"`
}

func IsUserTextModelID(modelID string) bool {
	return strings.HasPrefix(strings.TrimSpace(modelID), UserTextModelPrefix)
}

func IsUserTextChannel(channel model.ModelChannel) bool {
	return strings.HasPrefix(strings.TrimSpace(channel.ID), UserTextModelPrefix)
}

func ParseUserTextModelID(modelID string) (providerID, upstreamModel string, ok bool) {
	trimmed := strings.TrimSpace(modelID)
	if !strings.HasPrefix(trimmed, UserTextModelPrefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(trimmed, UserTextModelPrefix)
	providerID, upstreamModel, found := strings.Cut(rest, ":")
	providerID = strings.TrimSpace(providerID)
	upstreamModel = strings.TrimSpace(upstreamModel)
	if !found || providerID == "" || upstreamModel == "" {
		return "", "", false
	}
	return providerID, upstreamModel, true
}

func BuildUserTextProviderURL(baseURL, path string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if parsed, err := url.Parse(base); err == nil {
		if parsed.Path == "" || parsed.Path == "/" {
			base += "/v1"
		}
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return base + path
}

func UserTextProviderHTTPClient() *http.Client {
	return userTextProviderProxyClient
}

// NewUserTextProviderHTTPClient 返回带 SSRF IP 校验与重定向限制的 HTTP 客户端，禁止访问内网、回环及云元数据地址。
func NewUserTextProviderHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("无效的目标地址: %w", err)
			}
			targetIP, err := resolvePublicHostIP(ctx, host)
			if err != nil {
				return nil, err
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(targetIP.String(), port))
		},
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("重定向次数过多")
			}
			if _, err := normalizeAndValidateUserProviderURL(req.URL.String()); err != nil {
				return err
			}
			if len(via) > 0 && !strings.EqualFold(req.URL.Host, via[len(via)-1].URL.Host) {
				req.Header.Del("Authorization")
			}
			return nil
		},
	}
}

func normalizeUserProviderModality(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "audio":
		return "audio"
	case "music":
		return "music"
	case "sfx":
		return "sfx"
	default:
		return "text"
	}
}

func userProviderModalityLabel(modality string) string {
	switch normalizeUserProviderModality(modality) {
	case "audio":
		return "配音模型"
	case "music":
		return "音乐模型"
	case "sfx":
		return "音效模型"
	default:
		return "文本模型"
	}
}

func userProviderAudioPath(modality string) string {
	switch normalizeUserProviderModality(modality) {
	case "music":
		return "/audio/music"
	case "sfx":
		return "/audio/sfx"
	default:
		return "/audio/speech"
	}
}

func ListUserTextProviders(user model.AuthUser) ([]model.UserTextProvider, error) {
	if user.ID == "" || user.Role == model.UserRoleGuest {
		return []model.UserTextProvider{}, nil
	}
	items, err := repository.ListUserTextProviders(user.ID)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Modality = normalizeUserProviderModality(items[i].Modality)
	}
	return items, nil
}

func SaveUserTextProvider(ctx context.Context, user model.AuthUser, input SaveUserTextProviderInput) (model.UserTextProvider, error) {
	if user.ID == "" || user.Role == model.UserRoleGuest {
		return model.UserTextProvider{}, safeMessageError{message: "请先登录账号后再配置自有模型接口"}
	}
	id := strings.TrimSpace(input.ID)
	modality := normalizeUserProviderModality(input.Modality)
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return model.UserTextProvider{}, safeMessageError{message: "请填写接口名称"}
	}
	if utf8.RuneCountInString(name) > 50 {
		return model.UserTextProvider{}, safeMessageError{message: "接口名称不能超过 50 个字符"}
	}
	baseURL, err := validateUserProviderBaseURLWithDNS(ctx, input.BaseURL)
	if err != nil {
		return model.UserTextProvider{}, err
	}
	models, err := normalizeUserProviderModels(input.Models)
	if err != nil {
		return model.UserTextProvider{}, err
	}
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	apiKey := strings.TrimSpace(input.APIKey)
	if len(apiKey) > 512 {
		return model.UserTextProvider{}, safeMessageError{message: "API Key 长度不能超过 512 个字符"}
	}

	timestamp := now()
	isCreate := id == ""
	var item model.UserTextProvider
	if isCreate {
		if apiKey == "" {
			return model.UserTextProvider{}, safeMessageError{message: "请填写 API Key"}
		}
		newProviderID, idErr := newUserTextProviderID()
		if idErr != nil {
			return model.UserTextProvider{}, idErr
		}
		encrypted, encErr := encryptUserProviderAPIKey(user.ID, apiKey)
		if encErr != nil {
			return model.UserTextProvider{}, encErr
		}
		item = model.UserTextProvider{
			ID:              newProviderID,
			UserID:          user.ID,
			Modality:        modality,
			Name:            name,
			BaseURL:         baseURL,
			APIKeyEncrypted: encrypted,
			APIKeyHint:      maskUserProviderAPIKey(apiKey),
			Models:          models,
			Enabled:         enabled,
			CreatedAt:       timestamp,
			UpdatedAt:       timestamp,
		}
	} else {
		existing, exists, getErr := repository.GetUserTextProvider(user.ID, id)
		if getErr != nil {
			return model.UserTextProvider{}, getErr
		}
		if !exists {
			return model.UserTextProvider{}, safeMessageError{message: "自定义模型配置不存在"}
		}
		if strings.TrimSpace(input.Modality) == "" {
			modality = normalizeUserProviderModality(existing.Modality)
		}
		encrypted := existing.APIKeyEncrypted
		hint := existing.APIKeyHint
		if apiKey != "" {
			encrypted, err = encryptUserProviderAPIKey(user.ID, apiKey)
			if err != nil {
				return model.UserTextProvider{}, err
			}
			hint = maskUserProviderAPIKey(apiKey)
		}
		item = model.UserTextProvider{
			ID:              existing.ID,
			UserID:          user.ID,
			Modality:        modality,
			Name:            name,
			BaseURL:         baseURL,
			APIKeyEncrypted: encrypted,
			APIKeyHint:      hint,
			Models:          models,
			Enabled:         enabled,
			CreatedAt:       existing.CreatedAt,
			UpdatedAt:       timestamp,
		}
	}

	saved, err := repository.SaveUserTextProvider(item, isCreate, userTextProviderMaxCount)
	if errors.Is(err, repository.ErrUserTextProviderLimit) {
		return model.UserTextProvider{}, safeMessageError{message: fmt.Sprintf("最多可配置 %d 个自有模型接口", userTextProviderMaxCount)}
	}
	if errors.Is(err, repository.ErrUserTextProviderNotFound) {
		return model.UserTextProvider{}, safeMessageError{message: "自定义模型配置不存在"}
	}
	return saved, err
}

func DeleteUserTextProvider(user model.AuthUser, id string) error {
	if user.ID == "" || user.Role == model.UserRoleGuest {
		return safeMessageError{message: "未登录或权限不足"}
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return safeMessageError{message: "自定义文本模型配置不存在"}
	}
	err := repository.DeleteUserTextProvider(user.ID, id)
	if errors.Is(err, repository.ErrUserTextProviderNotFound) {
		return safeMessageError{message: "自定义文本模型配置不存在"}
	}
	return err
}

func TestUserTextProvider(ctx context.Context, user model.AuthUser, input TestUserTextProviderInput) (TestUserTextProviderResult, error) {
	if user.ID == "" || user.Role == model.UserRoleGuest {
		return TestUserTextProviderResult{}, safeMessageError{message: "请先登录账号"}
	}
	baseURLRaw := strings.TrimSpace(input.BaseURL)
	apiKey := strings.TrimSpace(input.APIKey)
	modality := normalizeUserProviderModality(input.Modality)
	if id := strings.TrimSpace(input.ID); id != "" && (apiKey == "" || baseURLRaw == "" || strings.TrimSpace(input.Modality) == "") {
		existing, exists, err := repository.GetUserTextProvider(user.ID, id)
		if err != nil {
			return TestUserTextProviderResult{}, err
		}
		if !exists {
			return TestUserTextProviderResult{}, safeMessageError{message: "自定义模型配置不存在"}
		}
		if strings.TrimSpace(input.Modality) == "" {
			modality = normalizeUserProviderModality(existing.Modality)
		}
		if baseURLRaw == "" {
			baseURLRaw = existing.BaseURL
		}
		if apiKey == "" {
			decrypted, decErr := decryptUserProviderAPIKey(user.ID, existing.APIKeyEncrypted)
			if decErr != nil {
				return TestUserTextProviderResult{}, safeMessageError{message: "已保存的 API Key 无法解密，请重新填写"}
			}
			apiKey = decrypted
		}
	}
	if apiKey == "" {
		return TestUserTextProviderResult{}, safeMessageError{message: "请先填写 API Key"}
	}
	baseURL, err := validateUserProviderBaseURLWithDNS(ctx, baseURLRaw)
	if err != nil {
		return TestUserTextProviderResult{}, err
	}

	client := NewUserTextProviderHTTPClient(20 * time.Second)
	started := time.Now()
	models, modelsErr := probeUserProviderModels(ctx, client, baseURL, apiKey)
	if models == nil {
		models = []string{}
	}
	testModel := strings.TrimSpace(input.Model)
	if testModel != "" {
		if modality != "text" {
			if audioErr := probeUserProviderAudioRequest(ctx, client, baseURL, apiKey, modality, testModel); audioErr != nil {
				return TestUserTextProviderResult{}, audioErr
			}
			testLabel := map[string]string{"audio": "语音合成", "music": "音乐生成", "sfx": "音效生成"}[modality]
			msg := fmt.Sprintf("%s %s %s测试通过", userProviderModalityLabel(modality), testModel, testLabel)
			if len(models) > 0 {
				msg = fmt.Sprintf("%s %s %s测试通过，同时拉取到 %d 个可用模型", userProviderModalityLabel(modality), testModel, testLabel, len(models))
			}
			return TestUserTextProviderResult{
				OK:        true,
				LatencyMs: time.Since(started).Milliseconds(),
				Models:    models,
				Message:   msg,
			}, nil
		}
		if chatErr := probeUserProviderChatCompletion(ctx, client, baseURL, apiKey, testModel); chatErr != nil {
			return TestUserTextProviderResult{}, chatErr
		}
		msg := fmt.Sprintf("模型 %s 对话测试通过", testModel)
		if len(models) > 0 {
			msg = fmt.Sprintf("模型 %s 对话测试通过，同时拉取到 %d 个可用模型", testModel, len(models))
		}
		return TestUserTextProviderResult{
			OK:        true,
			LatencyMs: time.Since(started).Milliseconds(),
			Models:    models,
			Message:   msg,
		}, nil
	}
	if modelsErr != nil {
		return TestUserTextProviderResult{}, modelsErr
	}
	message := "接口连通成功"
	if len(models) > 0 {
		message = fmt.Sprintf("连接成功，发现 %d 个模型", len(models))
	} else {
		message = "连接成功，但接口未返回模型列表，请手动填写模型 ID"
	}
	return TestUserTextProviderResult{
		OK:        true,
		LatencyMs: time.Since(started).Milliseconds(),
		Models:    models,
		Message:   message,
	}, nil
}

// ResolveUserTextModelChannel 解析用户自有文本模型标识 `byok:<providerId>:<upstreamModel>`；
// 非自有模型返回 (_, false, nil) 交由平台渠道继续处理。
func ResolveUserTextModelChannel(userID, modelID string) (ModelChannelSelection, bool, error) {
	return ResolveUserProviderModelChannel(userID, modelID, "text")
}

// ResolveUserProviderModelChannel 按模态（text / audio）解析用户自有模型标识 `byok:<providerId>:<upstreamModel>`。
func ResolveUserProviderModelChannel(userID, modelID, requiredModality string) (ModelChannelSelection, bool, error) {
	if !IsUserTextModelID(modelID) {
		return ModelChannelSelection{}, false, nil
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return ModelChannelSelection{}, true, safeMessageError{message: "未登录，无法使用自定义模型"}
	}
	providerID, upstreamModel, ok := ParseUserTextModelID(modelID)
	if !ok {
		return ModelChannelSelection{}, true, safeMessageError{message: "自定义模型格式无效"}
	}
	provider, exists, err := repository.GetUserTextProvider(userID, providerID)
	if err != nil {
		return ModelChannelSelection{}, true, err
	}
	if !exists || !provider.Enabled {
		return ModelChannelSelection{}, true, safeMessageError{message: "自定义模型不存在或已停用，请在模型配置中检查"}
	}
	expected := normalizeUserProviderModality(requiredModality)
	actual := normalizeUserProviderModality(provider.Modality)
	if actual != expected {
		return ModelChannelSelection{}, true, safeMessageError{message: fmt.Sprintf("该自定义接口为%s，无法用于%s", userProviderModalityLabel(actual), userProviderModalityLabel(expected))}
	}
	matched := false
	for _, item := range provider.Models {
		if strings.TrimSpace(item) == upstreamModel {
			matched = true
			break
		}
	}
	if !matched {
		return ModelChannelSelection{}, true, safeMessageError{message: "该模型未在自定义接口的模型列表中，请在模型配置中检查"}
	}
	baseURL, err := normalizeAndValidateUserProviderURL(provider.BaseURL)
	if err != nil {
		return ModelChannelSelection{}, true, err
	}
	apiKey, err := decryptUserProviderAPIKey(userID, provider.APIKeyEncrypted)
	if err != nil {
		return ModelChannelSelection{}, true, safeMessageError{message: "自定义模型 API Key 解密失败，请重新保存"}
	}
	return ModelChannelSelection{
		Channel: model.ModelChannel{
			ID:      UserTextModelPrefix + provider.ID,
			Name:    "BYOK:" + provider.Name,
			BaseURL: baseURL,
			APIKey:  apiKey,
			Enabled: true,
		},
		Model: model.ChannelModel{
			Model:         strings.TrimSpace(modelID),
			UpstreamModel: upstreamModel,
		},
	}, true, nil
}

func FirstEnabledUserProviderModel(userID, modality string) string {
	models := ListEnabledUserProviderModels(userID, modality)
	if len(models) == 0 {
		return ""
	}
	return models[0]
}

func ListEnabledUserProviderModels(userID, modality string) []string {
	items, err := repository.ListUserTextProviders(strings.TrimSpace(userID))
	if err != nil {
		return nil
	}
	target := normalizeUserProviderModality(modality)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if !item.Enabled || normalizeUserProviderModality(item.Modality) != target {
			continue
		}
		for _, m := range item.Models {
			if trimmed := strings.TrimSpace(m); trimmed != "" {
				out = append(out, UserTextModelPrefix+item.ID+":"+trimmed)
			}
		}
	}
	return out
}

func UserTextModelPricingResult(modelID string) PricingResult {
	return UserProviderModelPricingResult(modelID, "text")
}

func UserProviderModelPricingResult(modelID, modality string) PricingResult {
	normalized := normalizeUserProviderModality(modality)
	operation := "completion"
	switch normalized {
	case "audio":
		operation = "speech"
	case "music":
		operation = "music"
	case "sfx":
		operation = "sfx"
	}
	return PricingResult{
		Credits:        0,
		EffectiveRatio: 0,
		Source:         "user_byok",
		Snapshot: model.PricingSnapshot{
			Model:     strings.TrimSpace(modelID),
			Modality:  normalized,
			Operation: operation,
			Unit:      "request",
			Quantity:  1,
			Source:    "user_byok",
			Credits:   0,
		},
	}
}

func ScrubSecretText(text, secret string) string {
	secret = strings.TrimSpace(secret)
	if secret == "" || text == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "[REDACTED]")
}

func probeUserProviderModels(ctx context.Context, client *http.Client, baseURL, apiKey string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BuildUserTextProviderURL(baseURL, "/models"), nil)
	if err != nil {
		return nil, safeMessageError{message: "无法构建测试请求"}
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := client.Do(req)
	if err != nil {
		return nil, safeMessageError{message: "无法连接到接口：" + ScrubSecretText(err.Error(), apiKey)}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, safeMessageError{message: "读取模型列表响应失败"}
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return nil, safeMessageError{message: errtext.HTTP(resp.StatusCode, body, apiKey)}
	}
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, safeMessageError{message: "接口返回格式不是标准 OpenAI /models 列表，可填写具体模型 ID 进行对话测试"}
	}
	seen := make(map[string]struct{}, len(payload.Data))
	result := make([]string, 0, len(payload.Data))
	for _, item := range payload.Data {
		id := strings.TrimSpace(item.ID)
		if id == "" || len(id) > 160 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	sort.Strings(result)
	if len(result) > 300 {
		result = result[:300]
	}
	return result, nil
}

func probeUserProviderChatCompletion(ctx context.Context, client *http.Client, baseURL, apiKey, modelName string) error {
	payload, err := json.Marshal(map[string]any{
		"model":      modelName,
		"messages":   []map[string]string{{"role": "user", "content": "Reply with OK"}},
		"max_tokens": 8,
		"stream":     false,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, BuildUserTextProviderURL(baseURL, "/chat/completions"), bytes.NewReader(payload))
	if err != nil {
		return safeMessageError{message: "无法构建对话测试请求"}
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return safeMessageError{message: "无法连接到接口：" + ScrubSecretText(err.Error(), apiKey)}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return safeMessageError{message: "读取对话测试响应失败"}
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return safeMessageError{message: errtext.HTTP(resp.StatusCode, body, apiKey)}
	}
	var parsed struct {
		Choices []json.RawMessage `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Choices) == 0 {
		return safeMessageError{message: "接口返回了 200 状态，但响应体不是标准 OpenAI Chat Completions 格式"}
	}
	return nil
}

func probeUserProviderAudioSpeech(ctx context.Context, client *http.Client, baseURL, apiKey, modelName string) error {
	bodyMap := map[string]any{
		"model":           modelName,
		"input":           "你好",
		"voice":           "alloy",
		"response_format": "mp3",
	}
	AdaptAudioSpeechPayload(baseURL, modelName, bodyMap)
	payload, err := json.Marshal(bodyMap)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, BuildUserTextProviderURL(baseURL, "/audio/speech"), bytes.NewReader(payload))
	if err != nil {
		return safeMessageError{message: "无法构建语音合成测试请求"}
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return safeMessageError{message: "无法连接到接口：" + ScrubSecretText(err.Error(), apiKey)}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return safeMessageError{message: "读取语音合成测试响应失败"}
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return safeMessageError{message: errtext.HTTP(resp.StatusCode, body, apiKey)}
	}
	if len(body) == 0 {
		return safeMessageError{message: "语音合成接口返回空数据"}
	}
	if errMsg := agentAudioErrorMessage(body); errMsg != "" {
		return safeMessageError{message: ScrubSecretText(errMsg, apiKey)}
	}
	return nil
}

func probeUserProviderAudioRequest(ctx context.Context, client *http.Client, baseURL, apiKey, modality, modelName string) error {
	if normalizeUserProviderModality(modality) == "audio" {
		return probeUserProviderAudioSpeech(ctx, client, baseURL, apiKey, modelName)
	}
	prompt := "A short warm instrumental loop for connectivity test"
	if normalizeUserProviderModality(modality) == "sfx" {
		prompt = "A soft cinematic whoosh sound effect"
	}
	payload, err := json.Marshal(map[string]any{
		"model":           modelName,
		"prompt":          prompt,
		"response_format": "mp3",
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, BuildUserTextProviderURL(baseURL, userProviderAudioPath(modality)), bytes.NewReader(payload))
	if err != nil {
		return safeMessageError{message: "无法构建音频生成测试请求"}
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return safeMessageError{message: "无法连接到接口：" + ScrubSecretText(err.Error(), apiKey)}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return safeMessageError{message: "读取音频生成测试响应失败"}
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return safeMessageError{message: errtext.HTTP(resp.StatusCode, body, apiKey)}
	}
	if len(body) == 0 {
		return safeMessageError{message: "音频生成接口返回空数据"}
	}
	if errMsg := agentAudioErrorMessage(body); errMsg != "" {
		return safeMessageError{message: ScrubSecretText(errMsg, apiKey)}
	}
	return nil
}

func normalizeUserProviderModels(raw []string) ([]string, error) {
	seen := make(map[string]struct{}, len(raw))
	models := make([]string, 0, len(raw))
	for _, item := range raw {
		name := strings.TrimSpace(item)
		if name == "" {
			continue
		}
		if len(name) > 160 {
			return nil, safeMessageError{message: fmt.Sprintf("模型 ID「%s」过长（最多 160 字符）", name[:32])}
		}
		for i := 0; i < len(name); i++ {
			if name[i] < 0x20 || name[i] == 0x7f {
				return nil, safeMessageError{message: "模型 ID 包含非法控制字符"}
			}
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		models = append(models, name)
	}
	if len(models) == 0 {
		return nil, safeMessageError{message: "请至少填写或选择一个文本模型 ID"}
	}
	if len(models) > userTextProviderMaxModels {
		return nil, safeMessageError{message: fmt.Sprintf("单个接口最多配置 %d 个模型", userTextProviderMaxModels)}
	}
	return models, nil
}

func normalizeAndValidateUserProviderURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", safeMessageError{message: "请填写 Base URL"}
	}
	if len(trimmed) > 512 {
		return "", safeMessageError{message: "Base URL 过长"}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", safeMessageError{message: "Base URL 格式不正确"}
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", safeMessageError{message: "Base URL 仅支持 http:// 或 https:// 协议"}
	}
	if parsed.User != nil {
		return "", safeMessageError{message: "Base URL 不允许包含账号密码信息"}
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", safeMessageError{message: "Base URL 不允许包含查询参数或锚点"}
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if host == "" || len(host) > 255 {
		return "", safeMessageError{message: "Base URL 缺少有效域名或主机"}
	}
	if isForbiddenUserProviderHostname(host) {
		return "", safeMessageError{message: "不允许接入本地、内网或保留域名地址"}
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !isPublicAddr(ip) {
			return "", safeMessageError{message: "不允许接入内网、回环或保留 IP 地址"}
		}
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	lowerPath := strings.ToLower(parsed.Path)
	if strings.HasSuffix(lowerPath, "/chat/completions") {
		parsed.Path = parsed.Path[:len(parsed.Path)-len("/chat/completions")]
	} else if strings.HasSuffix(lowerPath, "/audio/speech") {
		parsed.Path = parsed.Path[:len(parsed.Path)-len("/audio/speech")]
	} else if strings.HasSuffix(lowerPath, "/audio/music") {
		parsed.Path = parsed.Path[:len(parsed.Path)-len("/audio/music")]
	} else if strings.HasSuffix(lowerPath, "/audio/sfx") {
		parsed.Path = parsed.Path[:len(parsed.Path)-len("/audio/sfx")]
	} else if strings.HasSuffix(lowerPath, "/models") {
		parsed.Path = parsed.Path[:len(parsed.Path)-len("/models")]
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return strings.TrimRight(parsed.String(), "/"), nil
}

func validateUserProviderBaseURLWithDNS(ctx context.Context, raw string) (string, error) {
	normalized, err := normalizeAndValidateUserProviderURL(raw)
	if err != nil {
		return "", err
	}
	parsed, _ := url.Parse(normalized)
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := resolvePublicHostIP(lookupCtx, parsed.Hostname()); err != nil {
		return "", err
	}
	return normalized, nil
}

func isForbiddenUserProviderHostname(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "" || host == "localhost" || host == "metadata.google.internal" || host == "metadata.goog" {
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".home.arpa", ".localdomain"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

func resolvePublicHostIP(ctx context.Context, host string) (netip.Addr, error) {
	if isForbiddenUserProviderHostname(host) {
		return netip.Addr{}, safeMessageError{message: "不允许接入本地、内网或保留域名地址"}
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !isPublicAddr(ip) {
			return netip.Addr{}, safeMessageError{message: "不允许接入内网、回环或保留 IP 地址"}
		}
		return ip.Unmap(), nil
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return netip.Addr{}, safeMessageError{message: "无法解析该接口域名，请检查 Base URL"}
	}
	var chosen netip.Addr
	for _, rawIP := range ips {
		ip := rawIP.Unmap()
		if !isPublicAddr(ip) {
			return netip.Addr{}, safeMessageError{message: "该域名解析到了内网或保留 IP，已拒绝访问"}
		}
		if !chosen.IsValid() || (ip.Is4() && !chosen.Is4()) {
			chosen = ip
		}
	}
	return chosen, nil
}

func isPublicAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() {
		return false
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsInterfaceLocalMulticast() || addr.IsUnspecified() {
		return false
	}
	for _, prefix := range userTextProviderBlockedPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

func userProviderEncryptionKey() ([32]byte, error) {
	secret := strings.TrimSpace(os.Getenv("USER_PROVIDER_ENCRYPTION_KEY"))
	if secret == "" {
		secret = strings.TrimSpace(config.Cfg.JWTSecret)
	}
	if len(secret) < 16 {
		return [32]byte{}, errors.New("服务端加密密钥未初始化")
	}
	return sha256.Sum256([]byte("infinite-canvas:user-text-provider:v1:" + secret)), nil
}

func encryptUserProviderAPIKey(userID, plaintext string) (string, error) {
	key, err := userProviderEncryptionKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), []byte(userID))
	return userTextProviderKeyPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func decryptUserProviderAPIKey(userID, ciphertext string) (string, error) {
	if !strings.HasPrefix(ciphertext, userTextProviderKeyPrefix) {
		return "", errors.New("unsupported ciphertext format")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, userTextProviderKeyPrefix))
	if err != nil {
		return "", err
	}
	key, err := userProviderEncryptionKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonceSize := gcm.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("ciphertext too short")
	}
	plain, err := gcm.Open(nil, raw[:nonceSize], raw[nonceSize:], []byte(userID))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func maskUserProviderAPIKey(apiKey string) string {
	apiKey = strings.TrimSpace(apiKey)
	if len(apiKey) <= 8 {
		return "****"
	}
	return apiKey[:3] + "****" + apiKey[len(apiKey)-4:]
}

func newUserTextProviderID() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "utp_" + hex.EncodeToString(buf), nil
}

var siliconFlowPresetVoices = map[string]bool{
	"alex": true, "benjamin": true, "charles": true, "david": true,
	"anna": true, "bella": true, "claire": true, "diana": true,
}

var openAIToSiliconFlowVoice = map[string]string{
	"alloy": "alex", "cedar": "alex",
	"onyx": "benjamin", "ash": "benjamin",
	"echo": "charles", "verse": "charles",
	"fable": "david",
	"nova":  "anna",
	"coral": "bella",
	"sage":  "claire", "ballad": "claire",
	"shimmer": "diana", "marin": "diana",
}

func isSiliconFlowAudioSpeech(baseURL, modelName string) bool {
	lowerModel := strings.ToLower(strings.TrimSpace(modelName))
	if strings.HasPrefix(lowerModel, "funaudiollm/cosyvoice") || strings.HasPrefix(lowerModel, "fnlp/moss-ttsd") {
		return true
	}
	if parsed, err := url.Parse(strings.TrimSpace(baseURL)); err == nil {
		host := strings.ToLower(parsed.Hostname())
		if host == "siliconflow.cn" || strings.HasSuffix(host, ".siliconflow.cn") || host == "siliconflow.com" || strings.HasSuffix(host, ".siliconflow.com") {
			return true
		}
	}
	return false
}

// AdaptAudioSpeechPayload 适配硅基流动等 OpenAI 兼容 TTS 上游的参数差异（模型前缀音色与移除不支持字段）。
func AdaptAudioSpeechPayload(baseURL, modelName string, payload map[string]any) {
	if payload == nil || !isSiliconFlowAudioSpeech(baseURL, modelName) {
		return
	}
	trimmedModel := strings.TrimSpace(modelName)
	rawVoice := strings.TrimSpace(fmt.Sprint(payload["voice"]))
	if rawVoice == "<nil>" {
		rawVoice = ""
	}
	if !strings.HasPrefix(rawVoice, "speech:") && !strings.Contains(rawVoice, ":") {
		lowerVoice := strings.ToLower(rawVoice)
		preset := "alex"
		if siliconFlowPresetVoices[lowerVoice] {
			preset = lowerVoice
		} else if mapped, ok := openAIToSiliconFlowVoice[lowerVoice]; ok {
			preset = mapped
		}
		if trimmedModel != "" {
			payload["voice"] = trimmedModel + ":" + preset
		} else {
			payload["voice"] = preset
		}
	}
	delete(payload, "instructions")
	if rawFmt := strings.ToLower(strings.TrimSpace(fmt.Sprint(payload["response_format"]))); rawFmt == "aac" || rawFmt == "flac" {
		payload["response_format"] = "mp3"
	}
}

// AdaptAudioSpeechRequestBody 对 /audio/speech JSON 请求体执行上游协议参数适配。
func AdaptAudioSpeechRequestBody(baseURL, modelName string, body []byte, contentType string) ([]byte, string) {
	if !isSiliconFlowAudioSpeech(baseURL, modelName) || len(body) == 0 {
		return body, contentType
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil || payload == nil {
		return body, contentType
	}
	AdaptAudioSpeechPayload(baseURL, modelName, payload)
	encoded, err := json.Marshal(payload)
	if err != nil {
		return body, contentType
	}
	return encoded, "application/json"
}
