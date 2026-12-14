// Package googleflow defines the contract with the administrator's Flow browser.
// Only prompts, reference media, generated media and visible balances cross it.
package googleflow

import (
	"errors"
	"time"
)

const (
	WorkerTTL   = 55 * time.Second
	ClaimWindow = 25 * time.Second
)

var (
	ErrAuth              = errors.New("Google Flow 工作端已断开")
	ErrAccount           = errors.New("请先登记该 Flow 邮箱并检查是否已停用或已有其他工作端")
	ErrTemporary         = errors.New("Google Flow 工作端暂时不可用")
	ErrInvalidParams     = errors.New("Google Flow 请求参数不支持")
	ErrSubmissionUnknown = errors.New("Google Flow 提交结果未知")
	ErrTaskFailed        = errors.New("Google Flow 生成失败")
)

type Request struct {
	Model       string   `json:"model"`
	Prompt      string   `json:"prompt"`
	AspectRatio string   `json:"aspectRatio"`
	Resolution  string   `json:"resolution"`
	Duration    int      `json:"duration"`
	References  [][]byte `json:"references,omitempty"`
}

type Worker struct {
	Email      string   `json:"email"`
	ID         string   `json:"worker"`
	Credits    *float64 `json:"credits"`
	Supports2K bool     `json:"supports2K"`
	Video      bool     `json:"video"`
	References bool     `json:"references"`
	Heartbeat  bool     `json:"heartbeat"`
	Disconnect bool     `json:"disconnect"`
}
