// Package scope 描述一个服务可以使用哪些出口，由用户在页面上设定。
package scope

// Use 是服务对一部分节点的用法。
type Use string

const (
	UseAutomatic Use = "automatic"
	// UseManual 表示只能由用户手动选定，不参与自动切换
	UseManual Use = "manual"
	UseNever  Use = "never"
)

func (use Use) isKnown() bool {
	return use == UseAutomatic || use == UseManual || use == UseNever
}
