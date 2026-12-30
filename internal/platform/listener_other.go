//go:build !windows

package platform

import "errors"

func ListeningProcessNames(int) ([]string, error) {
	return nil, errors.ErrUnsupported
}
