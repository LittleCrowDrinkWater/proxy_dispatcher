//go:build !windows

package systemproxy

import "errors"

type systemAccess struct{}

func (systemAccess) Read() (Settings, error) {
	return Settings{}, errors.ErrUnsupported
}

func (systemAccess) Write(Settings) error {
	return errors.ErrUnsupported
}
