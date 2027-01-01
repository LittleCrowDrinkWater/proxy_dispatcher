//go:build !windows

package browserpolicy

import (
	"errors"

	"proxy_dispatcher/internal/status"
)

type Policies struct{}

func New() Policies {
	return Policies{}
}

func (Policies) State() (status.BrowserProtection, error) {
	return status.BrowserProtectionUnsupported, nil
}

func (Policies) Set(bool) error {
	return errors.ErrUnsupported
}

func (Policies) apply(bool) error {
	return errors.ErrUnsupported
}
