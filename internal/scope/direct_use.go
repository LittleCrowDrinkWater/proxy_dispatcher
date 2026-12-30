package scope

// DirectUse 是服务对直连的用法。直连不是来源，不参与来源的排序，所以要说明它在前面还是后面。
type DirectUse string

const (
	// DirectAsConfigured 表示没有调整过，仍然按配置文件里的
	DirectAsConfigured DirectUse = ""

	DirectFirst  DirectUse = "first"
	DirectLast   DirectUse = "last"
	DirectManual DirectUse = "manual"
	DirectNever  DirectUse = "never"
)

func (use DirectUse) isKnown() bool {
	return use == DirectAsConfigured || use == DirectFirst || use == DirectLast || use == DirectManual || use == DirectNever
}
