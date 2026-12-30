// Package version 说明正在运行的是哪个版本。
package version

import (
	"regexp"
	"runtime/debug"
)

const unknown = "dev"

var releasePattern = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// Current 返回发布的版本号，例如 v1.2.0。自行编译的返回 dev 加上提交编号。
func Current() string {
	information, isAvailable := debug.ReadBuildInfo()
	if !isAvailable {
		return unknown
	}
	return describe(information)
}

func describe(information *debug.BuildInfo) string {
	if releasePattern.MatchString(information.Main.Version) {
		return information.Main.Version
	}
	for _, setting := range information.Settings {
		if setting.Key == "vcs.revision" && len(setting.Value) >= 7 {
			return unknown + "-" + setting.Value[:7]
		}
	}
	return unknown
}
