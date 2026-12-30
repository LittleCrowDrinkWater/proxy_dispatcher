//go:build !windows

package elevation

import (
	"context"
	"errors"

	"proxy_dispatcher/internal/status"
)

func NewInstallation(dataDir, corePath string) (Installation, error) {
	return Installation{dataDir: dataDir, corePath: corePath}, nil
}

func (installation Installation) Ensure(context.Context) error {
	return status.ErrTunUnsupported
}

func (installation Installation) Launch(context.Context) error {
	return status.ErrTunUnsupported
}

func Install(string, string, string) error {
	return errors.ErrUnsupported
}

func RequestUninstall() error {
	return errors.ErrUnsupported
}
