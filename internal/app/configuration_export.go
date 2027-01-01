package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/transfer"
)

const addedSourcesFile = "sources.json"

// choiceFiles 保存着用户在页面上的改动，都可以在其他电脑上使用。正在使用的出口不包含在内，换了网络要重新挑选。
var choiceFiles = []string{addedSourcesFile, "services.json", "page_rules.json", "source_order.json"}

// ExportConfiguration 返回能在其他电脑上使用的全部设置，超过 validity 之后不能再导入。
func (dispatcher *Dispatcher) ExportConfiguration(validity time.Duration) (transfer.File, error) {
	file, err := transfer.NewFile(validity, time.Now())
	if err != nil {
		return file, err
	}
	// 配置文件可能在启动之后改过，以现在的内容为准
	configured := *dispatcher.preferences.configured
	if path := configured.ConfigPath; path != "" {
		content, err := os.ReadFile(path)
		if err != nil {
			return file, fmt.Errorf("read the configuration file: %w", err)
		}
		latest, err := settings.Parse(content, path)
		if err != nil {
			return file, err
		}
		configured.Sources = latest.Sources
		if file.Config, err = transfer.Portable(content); err != nil {
			return file, err
		}
	}
	for _, name := range choiceFiles {
		content, err := os.ReadFile(filepath.Join(dispatcher.settings.DataDir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return file, fmt.Errorf("read %s: %w", name, err)
		}
		// 损坏的文件在启动时就没有使用，不带过去
		if json.Valid(content) {
			file.Choices[name] = content
		}
	}
	sources, err := loadSources(dispatcher.sourcesPath(), configured.Sources)
	if err != nil {
		return file, err
	}
	for _, source := range sources.list() {
		if source.Path == "" {
			continue
		}
		nodes, err := os.ReadFile(source.Path)
		if err != nil {
			dispatcher.logger.Warn("a source is exported without its nodes", "source", source.Name, "error", err)
		}
		file.Nodes[source.Name] = string(nodes)
	}
	file.Preferences = transfer.PreferencesOf(dispatcher.settings.Preferences())
	dispatcher.logger.Info("exported the configuration", "expires_at", file.ExpiresAt.Local().Format(time.DateTime))
	return file, nil
}
