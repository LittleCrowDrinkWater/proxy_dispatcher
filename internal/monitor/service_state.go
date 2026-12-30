package monitor

import (
	"slices"
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/settings"
)

type serviceState struct {
	name      string
	domains   []string
	isDefault bool
	// isRegionLimited 表示服务包含 Claude，直连所在的地区可能不能使用
	isRegionLimited bool
	policy          settings.Policy
	sensitivity     settings.Sensitivity
	selectors       []outlet.Selector
	// manualSelectors 选中的出口只能由用户手动选定
	manualSelectors []outlet.Selector
	// candidates 在每轮开始时按最新的登记结果重新计算
	candidates []outlet.Candidate
	// current 为空表示没有选中出口，请求正在被拒绝
	current string
	// isPinned 表示 current 由用户手动选定
	isPinned bool
	// isReordered 表示用户改了来源的顺序，还没有按新的顺序选过
	isReordered    bool
	isRejecting    bool
	lastSwitch     time.Time
	futileSearchAt time.Time
}

func (service *serviceState) hasCandidate(name string) bool {
	return slices.ContainsFunc(service.candidates, func(candidate outlet.Candidate) bool { return candidate.Name == name })
}

// allows 判断保存过的选择现在是否仍然有效。
func (service *serviceState) allows(selection Selection) bool {
	return slices.ContainsFunc(service.candidates, func(candidate outlet.Candidate) bool {
		return candidate.Name == selection.Outlet && (selection.IsPinned || !candidate.IsManualOnly)
	})
}
