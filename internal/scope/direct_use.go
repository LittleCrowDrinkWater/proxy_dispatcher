package scope

// DirectUse 是服务对直连的用法。直连不是来源，不参与来源的排序，所以要说明它在前面还是后面。
type DirectUse string

const (
	DirectFirst  DirectUse = "first"
	DirectLast   DirectUse = "last"
	DirectManual DirectUse = "manual"
	DirectNever  DirectUse = "never"
)

func (use DirectUse) isKnown() bool {
	return use == DirectFirst || use == DirectLast || use == DirectManual || use == DirectNever
}
