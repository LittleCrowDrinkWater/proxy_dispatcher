package settings

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

type Endpoint struct {
	Scheme   string
	Host     string
	Port     int
	Username string
	Password string
}

// ParseEndpoint 返回的错误不包含原文，因为地址里可能带有密码。
func ParseEndpoint(text string) (Endpoint, error) {
	parsed, err := url.Parse(text)
	if err != nil {
		return Endpoint{}, errors.New("endpoint is not a valid address")
	}
	if parsed.Scheme != "socks5" && parsed.Scheme != "http" {
		return Endpoint{}, errors.New("endpoint must start with socks5:// or http://")
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil || port < 1 || port > 65535 || parsed.Hostname() == "" {
		return Endpoint{}, errors.New("endpoint must contain a host and a port between 1 and 65535")
	}
	password, _ := parsed.User.Password()
	return Endpoint{
		Scheme:   parsed.Scheme,
		Host:     parsed.Hostname(),
		Port:     port,
		Username: parsed.User.Username(),
		Password: password,
	}, nil
}

func (endpoint Endpoint) Address() string {
	return net.JoinHostPort(endpoint.Host, strconv.Itoa(endpoint.Port))
}

func (endpoint Endpoint) IsLoopback() bool {
	if strings.EqualFold(endpoint.Host, "localhost") {
		return true
	}
	address := net.ParseIP(endpoint.Host)
	return address != nil && address.IsLoopback()
}
