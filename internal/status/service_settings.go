package status

import "proxy_dispatcher/internal/scope"

// ServiceSettings 是一个服务现在使用的设置，包括配置里的和用户在页面上改过的。
type ServiceSettings struct {
	Name        string      `json:"name"`
	Policy      string      `json:"policy"`
	Sensitivity string      `json:"sensitivity"`
	Scope       scope.Scope `json:"scope"`
	// IsPolicyCustom 和 IsScopeCustom 表示用户在页面上改过，不再跟随配置文件
	IsPolicyCustom bool `json:"is_policy_custom"`
	IsScopeCustom  bool `json:"is_scope_custom"`
	// IsAdded 表示服务是在页面上添加的，可以改名
	IsAdded bool `json:"is_added"`
	// DeletionProblem 说明服务为什么不能删除，可以删除时为空
	DeletionProblem string `json:"deletion_problem"`
	// UnsupportedRegions 是这个服务不能使用的地区，只有包含 Claude 的服务才有
	UnsupportedRegions []string `json:"unsupported_regions"`
}
