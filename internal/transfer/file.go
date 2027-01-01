// Package transfer 把一台电脑上的设置带到另一台电脑。
package transfer

import (
	"encoding/json"
	"time"

	"proxy_dispatcher/internal/settings"
)

const (
	// LongestValidity 是导出的文件最长的有效期
	LongestValidity = 7 * 24 * time.Hour

	// 末尾的数字在内容的含义改变时增加，旧版本的程序据此拒绝看不懂的文件
	currentFormat = "proxy_dispatcher_configuration_1"
)

// File 是导出的内容。它没有加密，里面有订阅地址和节点密码；有效期只让本程序拒绝导入，不能阻止别人打开文件查看。
type File struct {
	Format     string    `json:"format"`
	ExportedAt time.Time `json:"exported_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	// Config 是配置文件里能在其他电脑上使用的部分，没有配置文件时为空
	Config string `json:"config"`
	// Choices 是用户在页面上的各项改动，按保存它们的文件名
	Choices map[string]json.RawMessage `json:"choices"`
	// Nodes 是本机订阅文件的内容，按来源的名称
	Nodes       map[string]string `json:"nodes"`
	Preferences Preferences       `json:"preferences"`
}

func NewFile(validity time.Duration, now time.Time) (File, error) {
	if validity <= 0 || validity > LongestValidity {
		return File{}, settings.ProblemTransferInvalid
	}
	return File{
		Format: currentFormat, ExportedAt: now.UTC(), ExpiresAt: now.Add(validity).UTC(),
		Choices: make(map[string]json.RawMessage), Nodes: make(map[string]string),
	}, nil
}

// Check 确认文件由本程序导出，并且还在有效期内。
func (file File) Check(now time.Time) error {
	if file.Format != currentFormat {
		return settings.ProblemTransferInvalid
	}
	if !now.Before(file.ExpiresAt) {
		return settings.ProblemTransferExpired
	}
	return nil
}
