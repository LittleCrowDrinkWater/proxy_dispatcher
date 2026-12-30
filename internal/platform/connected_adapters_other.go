//go:build !windows

package platform

import "errors"

func ConnectedAdapters() ([]string, error) {
	return nil, errors.ErrUnsupported
}
