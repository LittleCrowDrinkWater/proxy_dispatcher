package probe

import "time"

// Answer 是网站对一次访问的应答。
type Answer struct {
	StatusCode int
	// Duration 从发起连接算起，到收到应答头为止
	Duration time.Duration
	// Region 是网站看到的国家或地区代码，没有提供时为空
	Region string
	// Address 是网站看到的 IP，来源与 Region 相同
	Address string
}
