//go:build !windows

package platform

import "errors"

func FindDefaultAdapter() (DefaultAdapter, error) {
	return DefaultAdapter{}, errors.ErrUnsupported
}
