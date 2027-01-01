package updater

import (
	"bytes"
	"io"
	"net/http"
	"strings"
)

// corruptingTransport 改动下载包的最后一个字节。
type corruptingTransport struct{}

func (corruptingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil || !strings.HasSuffix(request.URL.Path, ".zip") {
		return response, err
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	content[len(content)-1]++
	response.Body = io.NopCloser(bytes.NewReader(content))
	return response, nil
}
