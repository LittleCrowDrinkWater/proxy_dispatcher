package probe

import (
	"io"
	"strings"
)

const traceLimit = 4 * 1024

// readTrace 解析 Cloudflare 的查询结果，每行是一个「名称=内容」。读取失败时返回空结果。
func readTrace(body io.Reader) map[string]string {
	content, err := io.ReadAll(io.LimitReader(body, traceLimit))
	if err != nil {
		return nil
	}
	values := make(map[string]string)
	for line := range strings.Lines(string(content)) {
		if name, value, found := strings.Cut(strings.TrimSpace(line), "="); found {
			values[name] = value
		}
	}
	return values
}
