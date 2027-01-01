package updater

import (
	"slices"
	"strconv"
	"strings"
)

// IsRelease 判断版本号是不是正式发布的，自行编译的不是。
func IsRelease(version string) bool {
	return versionPattern.MatchString(version)
}

// IsNewer 判断 version 是否比 current 新，两者都必须是正式发布的版本号。
func IsNewer(version, current string) bool {
	return IsRelease(version) && IsRelease(current) && slices.Compare(numbersOf(version), numbersOf(current)) > 0
}

func numbersOf(version string) []int {
	var numbers []int
	for part := range strings.SplitSeq(strings.TrimPrefix(version, "v"), ".") {
		number, _ := strconv.Atoi(part)
		numbers = append(numbers, number)
	}
	return numbers
}
