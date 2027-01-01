package updater

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newPackage 生成一个下载包，键是文件在包里的完整名称。
func newPackage(test *testing.T, files map[string][]byte) []byte {
	test.Helper()
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for name, content := range files {
		entry, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			test.Fatal(err)
		}
		if _, err := entry.Write(content); err != nil {
			test.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		test.Fatal(err)
	}
	return archive.Bytes()
}

// startOrigin 模拟 GitHub 的发布页面，version 为空表示还没有公开发布过。
func startOrigin(test *testing.T, version string, content []byte) Origin {
	test.Helper()
	digest := sha256.Sum256(content)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case request.URL.Path == "/owner/releases/latest" && version == "":
			http.Redirect(writer, request, "/owner/releases", http.StatusFound)
		case request.URL.Path == "/owner/releases/latest":
			http.Redirect(writer, request, "/owner/releases/tag/"+version, http.StatusFound)
		case request.URL.Path == "/owner/releases", strings.HasPrefix(request.URL.Path, "/owner/releases/tag/"):
		case strings.HasSuffix(request.URL.Path, "/"+version+"/proxy_dispatcher_"+version+"_windows_amd64.zip"):
			_, _ = writer.Write(content)
		case strings.HasSuffix(request.URL.Path, "_windows_amd64.zip.sha256"):
			_, _ = writer.Write([]byte(hex.EncodeToString(digest[:]) + "  package.zip\n"))
		default:
			http.NotFound(writer, request)
		}
	}))
	test.Cleanup(server.Close)
	return Origin{Address: server.URL + "/owner"}
}
