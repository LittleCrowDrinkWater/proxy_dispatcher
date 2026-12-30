//go:build !windows

package platform

import "errors"

func (icon TrayIcon) Show() (ShownIcon, error) {
	return nil, errors.ErrUnsupported
}

func OpenAddress(string) error {
	return errors.ErrUnsupported
}
