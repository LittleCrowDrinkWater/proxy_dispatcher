//go:build !windows

package platform

func OwnsConsole() bool {
	return false
}
