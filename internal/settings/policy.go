package settings

type Policy string

const (
	PolicyPreferOrder   Policy = "prefer_order"
	PolicyLowestLatency Policy = "lowest_latency"
	PolicySticky        Policy = "sticky"
)

func (policy Policy) IsKnown() bool {
	return policy == PolicyPreferOrder || policy == PolicyLowestLatency || policy == PolicySticky
}
