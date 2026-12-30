//go:build !windows

package platform

// WatchExitRequests 在其他系统上不需要做任何事，这些情况都会收到终止信号。
func WatchExitRequests(func(isSessionEnding bool)) error {
	return nil
}

func IsSessionEnding() bool {
	return false
}
