package status

import "time"

type Service struct {
	Name        string   `json:"name"`
	Domains     []string `json:"domains"`
	IsDefault   bool     `json:"is_default"`
	Policy      string   `json:"policy"`
	Sensitivity string   `json:"sensitivity"`
	// Current 是正在使用的出口名称，为空表示请求正在被拒绝
	Current string `json:"current"`
	// IsPinned 表示 Current 由用户手动选定
	IsPinned   bool      `json:"is_pinned"`
	SwitchedAt time.Time `json:"switched_at,omitzero"`
	// IsReordering 表示来源的顺序刚改过，正在检查更靠前的来源，检查通过才会换过去
	IsReordering bool     `json:"is_reordering"`
	Standbys     []string `json:"standbys"`
	Candidates   []string `json:"candidates"`
	// ManualOnly 是 Candidates 中不参与自动切换的出口
	ManualOnly []string `json:"manual_only"`
}
