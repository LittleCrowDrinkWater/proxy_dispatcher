package web

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// contentTypes 不能交给标准库判断：它在 Windows 上读取注册表，而其他软件可能把 .js 登记成纯文本，
// 这时浏览器会拒绝执行脚本，页面一片空白。
var contentTypes = map[string]string{
	".css":  "text/css; charset=utf-8",
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".svg":  "image/svg+xml",
}

func serveStaticFiles(files fs.FS) http.Handler {
	server := http.FileServerFS(files)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		name := request.URL.Path
		if strings.HasSuffix(name, "/") {
			name += "index.html"
		}
		if contentType, isKnown := contentTypes[path.Ext(name)]; isKnown {
			writer.Header().Set("Content-Type", contentType)
		}
		server.ServeHTTP(writer, request)
	})
}
