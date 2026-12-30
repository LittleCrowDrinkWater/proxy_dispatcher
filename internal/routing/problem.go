package routing

// Problem 说明一条规则为什么不能用，页面据此显示原因。
type Problem string

const (
	ProblemKindUnknown     Problem = "kind_unknown"
	ProblemSiteInvalid     Problem = "site_invalid"
	ProblemSiteIsAddress   Problem = "site_is_address"
	ProblemProgramInvalid  Problem = "program_invalid"
	ProblemProgramBypassed Problem = "program_bypassed"
	ProblemNetworkInvalid  Problem = "network_invalid"
	ProblemNetworkTooBroad Problem = "network_too_broad"
	ProblemNetworkLocal    Problem = "network_local"
	ProblemTargetUnknown   Problem = "target_unknown"
	// ProblemRegionUnchecked 表示 Claude 的流量会走不检查地区的直连
	ProblemRegionUnchecked Problem = "region_unchecked"
	ProblemTooMany         Problem = "too_many"
)

func (problem Problem) Error() string {
	return string(problem)
}
