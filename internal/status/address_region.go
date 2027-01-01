package status

// AddressRegion 说明一个 IP 在哪里。
type AddressRegion struct {
	// IsPrivate 表示只在局域网或者本机里有效，不能说明用户在哪里
	IsPrivate bool `json:"is_private"`
	// Region 查不到时为空
	Region string `json:"region"`
}
