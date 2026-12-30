package source

import (
	"strconv"
	"strings"
	"time"
)

// Usage 是机场在订阅的应答里附带的流量和到期时间，不是每个机场都提供。
type Usage struct {
	UsedBytes  int64     `json:"used_bytes"`
	TotalBytes int64     `json:"total_bytes"`
	ExpiresAt  time.Time `json:"expires_at,omitzero"`
}

// parseUsage 解析形如「upload=1; download=2; total=3; expire=1700000000」的内容，没有可用的数字时返回空。
func parseUsage(header string) *Usage {
	values := make(map[string]int64)
	for field := range strings.SplitSeq(header, ";") {
		name, text, _ := strings.Cut(field, "=")
		// 有的机场会给出小数或科学计数法
		value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err == nil && value > 0 && value < 1<<62 {
			values[strings.ToLower(strings.TrimSpace(name))] = int64(value)
		}
	}
	if len(values) == 0 {
		return nil
	}
	usage := &Usage{UsedBytes: values["upload"] + values["download"], TotalBytes: values["total"]}
	if expire := values["expire"]; expire > 0 {
		usage.ExpiresAt = time.Unix(expire, 0)
	}
	return usage
}
