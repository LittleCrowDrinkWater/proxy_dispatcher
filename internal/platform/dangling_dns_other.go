//go:build !windows

package platform

func ResetDanglingDNS() ([]string, error) {
	return nil, nil
}
