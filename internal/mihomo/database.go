package mihomo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"proxy_dispatcher/internal/platform"
)

const (
	databaseHost      = "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/"
	databaseSizeLimit = 64 << 20
)

// Database 是 mihomo 官方发布的数据文件，同一位置附带 SHA-256 校验文件。
type Database struct {
	Name    string
	Address string
}

var (
	// IPDatabase 记录每个 IP 所在的国家或地区。
	IPDatabase = Database{Name: "geoip.metadb", Address: databaseHost + "geoip.metadb"}
	// DomainDatabase 记录哪些域名属于国内网站，哪些属于国外网站。
	DomainDatabase = Database{Name: "geosite.dat", Address: databaseHost + "geosite.dat"}
)

func (database Database) Exists(dataDir string) bool {
	information, err := os.Stat(database.path(dataDir))
	return err == nil && information.Size() > 0
}

// Download 下载并校验，成功之后才取代原来的文件。
//
// 不能交给 mihomo 自行下载：它下载失败时会拒绝整份配置，导致代理完全无法启动。
func (database Database) Download(ctx context.Context, client *http.Client, dataDir string) error {
	checksum, err := download(ctx, client, database.Address+".sha256sum")
	if err != nil {
		return err
	}
	content, err := download(ctx, client, database.Address)
	if err != nil {
		return err
	}
	expected, _, _ := strings.Cut(strings.TrimSpace(string(checksum)), " ")
	actual := sha256.Sum256(content)
	if !strings.EqualFold(expected, hex.EncodeToString(actual[:])) {
		return fmt.Errorf("the checksum of %s does not match", database.Name)
	}
	if err := platform.ReplaceFile(database.path(dataDir), content); err != nil {
		return fmt.Errorf("save %s: %w", database.Name, err)
	}
	return nil
}

// Remove 在文件不存在时不算失败，mihomo 发现文件损坏时可能已经删除了它。
func (database Database) Remove(dataDir string) error {
	if err := os.Remove(database.path(dataDir)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", database.Name, err)
	}
	return nil
}

func (database Database) path(dataDir string) string {
	return filepath.Join(dataDir, database.Name)
}

func download(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("create download request: %w", err)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download a database: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download a database: server returned %d", response.StatusCode)
	}
	var content bytes.Buffer
	if _, err := io.Copy(&content, http.MaxBytesReader(nil, response.Body, databaseSizeLimit)); err != nil {
		return nil, fmt.Errorf("download a database: %w", err)
	}
	return content.Bytes(), nil
}
