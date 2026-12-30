package status

// Source 是配置里的一个代理来源，它的出口在 Snapshot.Outlets 中。
type Source struct {
	Name string `json:"name"`
	Type string `json:"type"`
}
