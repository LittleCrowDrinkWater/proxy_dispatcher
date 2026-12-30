package routing

// Service 是规则可以指向的服务。
type Service struct {
	Name string
	// CanCarryClaude 为假表示服务可能使用直连，而且不检查直连所在的地区
	CanCarryClaude bool
}
