package mihomo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"proxy_dispatcher/internal/platform"
)

const (
	// GeoDatabaseAddress 是 mihomo 官方发布的 IP 数据库，同一位置附带 SHA-256 校验文件。
	GeoDatabaseAddress = "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.metadb"

	geoDatabaseName      = "geoip.metadb"
	geoDatabaseSizeLimit = 64 << 20
)

func HasGeoDatabase(dataDir string) bool {
	information, err := os.Stat(filepath.Join(dataDir, geoDatabaseName))
	return err == nil && information.Size() > 0
}

// DownloadGeoDatabase 下载并校验 IP 数据库。
//
// 不能交给 mihomo 自行下载：它下载失败时会拒绝整份配置，导致代理完全无法启动。
func DownloadGeoDatabase(ctx context.Context, address, dataDir string) error {
	checksum, err := download(ctx, address+".sha256sum")
	if err != nil {
		return err
	}
	content, err := download(ctx, address)
	if err != nil {
		return err
	}
	expected, _, _ := strings.Cut(strings.TrimSpace(string(checksum)), " ")
	actual := sha256.Sum256(content)
	if !strings.EqualFold(expected, hex.EncodeToString(actual[:])) {
		return fmt.Errorf("ip database checksum does not match")
	}
	if err := platform.ReplaceFile(filepath.Join(dataDir, geoDatabaseName), content); err != nil {
		return fmt.Errorf("save ip database: %w", err)
	}
	return nil
}

func download(ctx context.Context, address string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("create download request: %w", err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download ip database: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download ip database: server returned %d", response.StatusCode)
	}
	var content bytes.Buffer
	if _, err := io.Copy(&content, http.MaxBytesReader(nil, response.Body, geoDatabaseSizeLimit)); err != nil {
		return nil, fmt.Errorf("download ip database: %w", err)
	}
	return content.Bytes(), nil
}
