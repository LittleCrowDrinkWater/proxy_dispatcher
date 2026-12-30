//go:build !windows

package platform

import "errors"

func (icon TrayIcon) Show() (func(), error) {
	return nil, errors.ErrUnsupported
}

func OpenAddress(string) error {
	return errors.ErrUnsupported
}
