//go:build !windows

package platform

import "errors"

// CanUseLocation 只支持 Windows。
func CanUseLocation() (bool, error) {
	return false, errors.ErrUnsupported
}
