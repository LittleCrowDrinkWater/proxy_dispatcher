package status

// PrivacyReport 是外部网站现在能得到的信息。页面自己才能得到的部分不在这里，例如时区。
type PrivacyReport struct {
	// Address 是网站看到的 IP，打不开检测网站时为空
	Address string `json:"address"`
	// Region 是这个 IP 所在国家或地区的代码
	Region string `json:"region"`
	Route
	DNSRoute DNSRoute `json:"dns_route"`
	// DNSRegion 是网站按 DNS 查询推断出的用户所在地，查不到时为空
	DNSRegion string `json:"dns_region"`
	// IsDNSFailing 表示查询没有得到应答
	IsDNSFailing bool           `json:"is_dns_failing"`
	Location     LocationAccess `json:"location"`
}
