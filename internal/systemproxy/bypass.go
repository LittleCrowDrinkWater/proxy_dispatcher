package systemproxy

import (
	"fmt"
	"strings"
)

// bypassList 列出不经过代理的目标。Windows 只支持通配符，不支持子网掩码，所以 172.16.0.0/12 要逐段写出。
// 末尾的 <local> 表示不带点的主机名。
func bypassList() string {
	patterns := []string{"localhost", "127.*", "10.*"}
	for segment := 16; segment <= 31; segment++ {
		patterns = append(patterns, fmt.Sprintf("172.%d.*", segment))
	}
	return strings.Join(append(patterns, "192.168.*", "169.254.*", "*.local", "*.lan", "<local>"), ";")
}
