package service

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

const maxUserPreferencesBytes = 64 << 10

var userPreferenceKeys = map[string]bool{"theme": true, "aiConfig": true, "imageQuickTools": true, "agentSettings": true}
var aiPreferenceKeys = map[string]bool{
	"model": true, "imageModel": true, "videoModel": true, "textModel": true, "audioModel": true,
	"textReasoningEffort": true, "textContextWindow": true, "textMaxOutputTokens": true, "textTemperature": true,
	"audioVoice": true, "audioFormat": true, "audioSpeed": true, "audioInstructions": true,
	"videoSeconds": true, "vquality": true, "videoGenerateAudio": true, "videoWatermark": true,
	"quality": true, "size": true, "count": true, "canvasImageCount": true,
}

type UserTextModelConfig struct {
	ReasoningEffort string
	ContextWindow   int
	MaxOutputTokens int
	Temperature     *float64
}

func UserTextModelSettings(userID string) UserTextModelConfig {
	cfg := UserTextModelConfig{
		ContextWindow:   agentDefaultContextWindow,
		MaxOutputTokens: agentMaxOutputTokens,
	}
	if strings.TrimSpace(userID) == "" {
		return cfg
	}
	raw, err := UserPreferences(userID)
	if err != nil || len(raw) == 0 {
		return cfg
	}
	var payload struct {
		AIConfig map[string]string `json:"aiConfig"`
	}
	if json.Unmarshal(raw, &payload) != nil || len(payload.AIConfig) == 0 {
		return cfg
	}
	switch strings.ToLower(strings.TrimSpace(payload.AIConfig["textReasoningEffort"])) {
	case "none", "low", "medium", "high", "xhigh":
		cfg.ReasoningEffort = strings.ToLower(strings.TrimSpace(payload.AIConfig["textReasoningEffort"]))
	}
	if parsed, err := strconv.Atoi(strings.TrimSpace(payload.AIConfig["textContextWindow"])); err == nil && parsed >= 16384 && parsed <= 2097152 {
		cfg.ContextWindow = parsed
	}
	if parsed, err := strconv.Atoi(strings.TrimSpace(payload.AIConfig["textMaxOutputTokens"])); err == nil && parsed >= 1024 && parsed <= 262144 {
		cfg.MaxOutputTokens = parsed
	}
	if tempStr := strings.TrimSpace(payload.AIConfig["textTemperature"]); tempStr != "" {
		if parsed, err := strconv.ParseFloat(tempStr, 64); err == nil && parsed >= 0 && parsed <= 2 {
			cfg.Temperature = &parsed
		}
	}
	return cfg
}

func UserPreferences(userID string) (json.RawMessage, error) {
	item, found, err := repository.GetUserPreference(userID)
	if err != nil || !found || !json.Valid([]byte(item.Data)) {
		return json.RawMessage(`{}`), err
	}
	return json.RawMessage(item.Data), nil
}

func SaveUserPreferences(userID string, data json.RawMessage) (json.RawMessage, error) {
	if len(data) == 0 || len(data) > maxUserPreferencesBytes {
		return nil, safeMessageError{message: "用户偏好为空或过大"}
	}
	var value map[string]json.RawMessage
	if err := json.Unmarshal(data, &value); err != nil || value == nil {
		return nil, safeMessageError{message: "用户偏好格式不正确"}
	}
	for key, raw := range value {
		if !userPreferenceKeys[key] || !validUserPreferenceValue(key, raw) {
			return nil, safeMessageError{message: "用户偏好字段不正确"}
		}
	}
	normalized, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	item := model.UserPreference{UserID: userID, Data: string(normalized), UpdatedAt: now()}
	if err := repository.SaveUserPreference(item); err != nil {
		return nil, err
	}
	return normalized, nil
}

func validUserPreferenceValue(key string, raw json.RawMessage) bool {
	if key == "theme" {
		var theme string
		return json.Unmarshal(raw, &theme) == nil && (theme == "light" || theme == "dark")
	}
	if key == "aiConfig" {
		return validAIConfigPreferences(raw)
	}
	if key == "imageQuickTools" {
		return validImageQuickToolsPreferences(raw)
	}
	return validAgentSettingsPreferences(raw)
}

func validAIConfigPreferences(raw json.RawMessage) bool {
	var value map[string]json.RawMessage
	if json.Unmarshal(raw, &value) != nil || value == nil {
		return false
	}
	for key, item := range value {
		var text string
		if !aiPreferenceKeys[key] || json.Unmarshal(item, &text) != nil {
			return false
		}
	}
	return true
}

func validImageQuickToolsPreferences(raw json.RawMessage) bool {
	var value map[string]json.RawMessage
	if json.Unmarshal(raw, &value) != nil || value == nil {
		return false
	}
	for key, item := range value {
		if key == "showLabels" {
			var showLabels bool
			if json.Unmarshal(item, &showLabels) != nil {
				return false
			}
			continue
		}
		if key != "ids" {
			return false
		}
		var ids []string
		if json.Unmarshal(item, &ids) != nil || len(ids) > 64 {
			return false
		}
	}
	return true
}

func validAgentSettingsPreferences(raw json.RawMessage) bool {
	var value map[string]json.RawMessage
	if json.Unmarshal(raw, &value) != nil || len(value) < 1 || len(value) > 6 {
		return false
	}
	var configured bool
	if json.Unmarshal(value["configured"], &configured) != nil {
		return false
	}
	for key := range value {
		if key != "configured" && key != "autonomy" && key != "maxToolCalls" && key != "maxMediaCalls" && key != "maxDurationSec" && key != "maxCredits" {
			return false
		}
	}
	if rawAutonomy, exists := value["autonomy"]; exists {
		var autonomy string
		if json.Unmarshal(rawAutonomy, &autonomy) != nil || (autonomy != agentAutonomyCautious && autonomy != agentAutonomyStandard && autonomy != agentAutonomyAutonomous) {
			return false
		}
	}
	for key, bounds := range map[string][2]int{"maxToolCalls": {1, 120}, "maxMediaCalls": {1, 60}, "maxDurationSec": {60, 7200}, "maxCredits": {1, 100000}} {
		if rawValue, exists := value[key]; exists {
			var number int
			if json.Unmarshal(rawValue, &number) != nil || number < bounds[0] || number > bounds[1] {
				return false
			}
		}
	}
	return true
}
