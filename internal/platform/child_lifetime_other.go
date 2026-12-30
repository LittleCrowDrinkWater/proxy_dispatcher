//go:build !windows

package platform

func EndChildrenWithThisProcess() error {
	return nil
}
