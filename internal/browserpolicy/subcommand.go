// Package browserpolicy 让 Chrome 和 Edge 的网页通话功能（WebRTC）不能绕过代理。
//
// WebRTC 会直接从物理网卡发送数据，TUN 也拦不住，网站因此能得到真实的 IP。
package browserpolicy

import "fmt"

// Subcommand 由主程序在取得授权后使用，后面是 on 或 off。
const Subcommand = "browser_policy"

const (
	turnOn  = "on"
	turnOff = "off"
)

// IsSubcommand 判断命令行参数是否应该交给 RunSubcommand。
func IsSubcommand(arguments []string) bool {
	return len(arguments) == 2 && arguments[0] == Subcommand
}

func RunSubcommand(arguments []string) error {
	switch arguments[1] {
	case turnOn:
		return New().apply(true)
	case turnOff:
		return New().apply(false)
	default:
		return fmt.Errorf("expected %s or %s, got %q", turnOn, turnOff, arguments[1])
	}
}
