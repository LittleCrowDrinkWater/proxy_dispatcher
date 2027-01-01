package scope

// Problem 说明一个服务为什么不能这样设置，页面据此显示原因。
type Problem string

const (
	ProblemInvalid Problem = "settings_invalid"
	// ProblemNothingAutomatic 表示没有一个出口可以自动选择，服务会一直拒绝请求
	ProblemNothingAutomatic Problem = "nothing_automatic"
	ProblemNameInvalid      Problem = "name_invalid"
	ProblemNameTaken        Problem = "name_taken"
	ProblemTooManyServices  Problem = "too_many_services"
	// ProblemConfigured 表示服务写在配置文件里，不能在页面上改名
	ProblemConfigured Problem = "service_configured"
	// ProblemDefault 表示没有其他规则匹配的流量都使用这个服务，不能删除
	ProblemDefault Problem = "service_default"
	// ProblemRegionLimited 表示 Claude 的地区检查由这个服务负责，不能删除
	ProblemRegionLimited Problem = "service_region_limited"
)

func (problem Problem) Error() string {
	return string(problem)
}
