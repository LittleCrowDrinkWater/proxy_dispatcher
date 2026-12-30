//go:build !windows

// Package autostart 登记登录 Windows 时要自动启动的程序。
package autostart

import "errors"

type Entry struct{}

func New() Entry {
	return Entry{}
}

func (Entry) Arguments() ([]string, error) {
	return nil, errors.ErrUnsupported
}

func (Entry) Set([]string) error {
	return errors.ErrUnsupported
}

func (Entry) Remove() error {
	return errors.ErrUnsupported
}
