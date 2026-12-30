package source

import (
	"bytes"
	"encoding/base64"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

var nodeLinkPattern = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.-]*)://\S`)

// hasNodes 粗略判断内容是不是节点列表，具体的参数由 mihomo 解析。
// 订阅失效时，服务器常常返回一个网页或者一句提示，用它覆盖原来的节点就全都没有了。
func hasNodes(content []byte) bool {
	var document struct {
		Proxies []any `yaml:"proxies"`
	}
	if yaml.Unmarshal(content, &document) == nil && len(document.Proxies) > 0 {
		return true
	}
	return hasNodeLinks(string(content)) || hasNodeLinks(decodeLinks(content))
}

func hasNodeLinks(text string) bool {
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		matched := nodeLinkPattern.FindStringSubmatch(line)
		if matched == nil {
			continue
		}
		// 不带账号的多半是普通网址，不是 HTTP 代理
		isWebsite := strings.HasPrefix(strings.ToLower(matched[1]), "http") && !strings.Contains(line, "@")
		if !isWebsite {
			return true
		}
	}
	return false
}

func decodeLinks(content []byte) string {
	compact := bytes.TrimRight(bytes.Join(bytes.Fields(content), nil), "=")
	for _, encoding := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		if decoded, err := encoding.DecodeString(string(compact)); err == nil {
			return string(decoded)
		}
	}
	return ""
}
