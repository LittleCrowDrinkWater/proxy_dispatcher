package routing

// Action 是命中规则的流量的去向。
type Action string

const (
	ActionService Action = "service"
	ActionDirect  Action = "direct"
	ActionBlock   Action = "block"
)
