package source

import (
	"fmt"
	"os"
	"path/filepath"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/settings"
)

const providerDirectory = "providers"

// newFileProvider 返回读取本地文件的节点列表。mihomo 只允许读取工作目录内的文件。
func newFileProvider(configured settings.SourceSettings) map[string]any {
	return map[string]any{
		"type":           "file",
		"path":           "./" + providerDirectory + "/" + configured.Name + ".yaml",
		"exclude-filter": configured.Exclude,
		"override":       map[string]any{"additional-prefix": configured.Name + "/"},
		"health-check":   map[string]any{"enable": false},
	}
}

func nodeFile(dataDir, name string) string {
	return filepath.Join(dataDir, providerDirectory, name+".yaml")
}

func createProviderDirectory(dataDir string) error {
	if err := os.MkdirAll(filepath.Join(dataDir, providerDirectory), 0o700); err != nil {
		return fmt.Errorf("create provider directory: %w", err)
	}
	return nil
}

func writeProviderFile(dataDir, name string, content []byte) error {
	if err := createProviderDirectory(dataDir); err != nil {
		return err
	}
	if err := platform.ReplaceFile(nodeFile(dataDir, name), content); err != nil {
		return fmt.Errorf("write provider file: %w", err)
	}
	return nil
}
