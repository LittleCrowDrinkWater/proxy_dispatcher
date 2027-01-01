package mihomo

import (
	"fmt"
	"net/netip"
	"os"
	"strings"

	"github.com/oschwald/maxminddb-golang/v2"
)

// Regions 按 IP 数据库查出每个地址所在国家或地区的代码，查不到的为空。只读取本机的文件，不会把地址发给任何人。
func (database Database) Regions(dataDir string, addresses []netip.Addr) ([]string, error) {
	content, err := os.ReadFile(database.path(dataDir))
	if err != nil {
		return nil, fmt.Errorf("read the ip database: %w", err)
	}
	reader, err := maxminddb.OpenBytes(content)
	if err != nil {
		return nil, fmt.Errorf("open the ip database: %w", err)
	}
	defer reader.Close()
	regions := make([]string, len(addresses))
	for i, address := range addresses {
		var found any
		if err := reader.Lookup(address.Unmap()).Decode(&found); err != nil {
			return nil, fmt.Errorf("look up an address: %w", err)
		}
		regions[i] = regionCode(found)
	}
	return regions, nil
}

// regionCode 从一个代码或者一组代码里挑出国家或地区，其余的是 google 这样的公司名称。
func regionCode(found any) string {
	codes, isList := found.([]any)
	if !isList {
		codes = []any{found}
	}
	for _, code := range codes {
		if text, isText := code.(string); isText && len(text) == 2 {
			return strings.ToUpper(text)
		}
	}
	return ""
}
