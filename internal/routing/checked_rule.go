package routing

// CheckedRule 是一条已经保存的规则。Problem 不为空时它没有生效，通常是保存之后配置改过。
type CheckedRule struct {
	Rule
	Problem Problem `json:"problem"`
}
