package scope

import "proxy_dispatcher/internal/settings"

// Change 是用户在页面上对一个服务的调整，没有调整的部分继续使用配置里的。
type Change struct {
	// Policy 为空表示没有调整
	Policy settings.Policy `json:"policy"`
	// Sensitivity 为空和 standard 都表示没有调整，配置文件里没有这一项
	Sensitivity settings.Sensitivity `json:"sensitivity"`
	// Scope 为空表示没有调整
	Scope *Scope `json:"scope"`
}

func (change Change) IsEmpty() bool {
	return change.Policy == "" && (change.Sensitivity == "" || change.Sensitivity == settings.SensitivityStandard) && change.Scope == nil
}

func (change Change) IsValid() bool {
	return (change.Policy == "" || change.Policy.IsKnown()) && (change.Sensitivity == "" || change.Sensitivity.IsKnown()) && (change.Scope == nil || change.Scope.IsValid())
}
