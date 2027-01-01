// Package databasetest 生成很小的 IP 数据库和域名名单，供测试使用。
package databasetest

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/http"
	"path"
	"strings"
)

// 测试用的域名名单把这个域名和它的子域名算作国内网站，ForeignDomain 算作常见的国外网站。
const (
	DomesticDomain = "domestic.test"
	ForeignDomain  = "foreign.test"
)

// IPDatabase 只区分地址的第一位：小于 128.0.0.0 的在日本，其余的属于 google，在美国。
func IPDatabase() []byte {
	const nodeCount, separator = 1, 16
	first, second := text("jp"), append([]byte{0x02, 0x04}, append(text("google"), text("us")...)...)
	var database bytes.Buffer
	for _, offset := range []int{0, len(first)} {
		record := binary.BigEndian.AppendUint32(nil, uint32(nodeCount+separator+offset))
		database.Write(record[1:])
	}
	database.Write(make([]byte, separator))
	database.Write(first)
	database.Write(second)
	database.WriteString("\xab\xcd\xefMaxMind.com")
	fields := [][]byte{
		text("binary_format_major_version"), {0xa1, 2},
		text("binary_format_minor_version"), {0xa0},
		text("build_epoch"), {0x04, 0x02, 1, 0, 0, 0},
		text("database_type"), text("Meta-geoip0"),
		text("description"), {0xe0},
		text("ip_version"), {0xa1, 4},
		text("languages"), {0x00, 0x04},
		text("node_count"), {0xc1, nodeCount},
		text("record_size"), {0xa1, 24},
	}
	database.WriteByte(0xe0 | byte(len(fields)/2))
	for _, field := range fields {
		database.Write(field)
	}
	return database.Bytes()
}

func text(value string) []byte {
	return append([]byte{0x40 | byte(len(value))}, value...)
}

// 顺序必须固定，否则每次生成的内容和校验值都不同
var domainGroups = [][2]string{
	{"CN", DomesticDomain}, {"PRIVATE", "private.test"}, {"GEOLOCATION-!CN", ForeignDomain},
	{"GOOGLE", "google.test"}, {"APPLE", "apple.test"}, {"MICROSOFT", "microsoft.test"}, {"STEAM", "steam.test"},
}

// DomainDatabase 包含本程序用到的全部分组。
func DomainDatabase() []byte {
	return buildDomainDatabase(domainGroups)
}

// IncompleteDomainDatabase 能正常读取，但是只有国内网站。
func IncompleteDomainDatabase() []byte {
	return buildDomainDatabase(domainGroups[:1])
}

func buildDomainDatabase(groups [][2]string) []byte {
	var database []byte
	for _, entry := range groups {
		group, domain := entry[0], entry[1]
		// 类型 2 表示匹配这个域名和它的子域名，标记 cn 表示在国内有服务器
		content := append([]byte{0x08, 2}, message(2, []byte(domain))...)
		content = append(content, message(3, append(message(1, []byte("cn")), 0x10, 1))...)
		database = append(database, message(1, append(message(1, []byte(group)), message(2, content)...))...)
	}
	return database
}

func message(field byte, content []byte) []byte {
	return append(binary.AppendUvarint([]byte{field<<3 | 2}, uint64(len(content))), content...)
}

// Handler 按文件名提供数据库和它们的校验文件，与官方的发布位置相同。
func Handler() http.Handler {
	files := map[string][]byte{"geoip.metadb": IPDatabase(), "geosite.dat": DomainDatabase()}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		name, isChecksum := strings.CutSuffix(path.Base(request.URL.Path), ".sha256sum")
		content, exists := files[name]
		switch {
		case !exists:
			writer.WriteHeader(http.StatusNotFound)
		case isChecksum:
			_, _ = fmt.Fprintf(writer, "%x  %s\n", sha256.Sum256(content), name)
		default:
			_, _ = writer.Write(content)
		}
	})
}
