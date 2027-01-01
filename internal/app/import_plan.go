package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/transfer"
)

const (
	preferencesFile = "preferences.json"
	// importedNodes 里是随设置带过来的订阅文件
	importedNodes = "imported_sources"
)

// importPlan 是导入之后的内容，还没有写入。
type importPlan struct {
	configPath string
	files      fileSet
	// configured 只来自配置文件，effective 还包含设置页上的改动
	configured *settings.Settings
	effective  *settings.Settings
	// sources 是全部来源，包括页面上添加的
	sources []settings.SourceSettings
}

// planImport 把文件换成放在 dataDir 里的内容，还不写入。configPath 是这台电脑的配置文件，可以还不存在。
func planImport(file transfer.File, present *settings.Settings, values settings.Preferences, configPath, dataDir string) (*importPlan, error) {
	plan := &importPlan{configPath: configPath, files: make(fileSet)}
	nodePath := func(source string) string { return filepath.Join(dataDir, importedNodes, source+".yaml") }
	for source, nodes := range file.Nodes {
		// 名称会成为文件名，不能让它指向别的文件夹
		if !settings.IsSourceName(source) {
			return nil, settings.ProblemTransferInvalid
		}
		plan.files[nodePath(source)] = []byte(nodes)
	}
	if err := plan.addConfig(file, present, nodePath); err != nil {
		return nil, err
	}
	added, err := plan.addChoices(file, dataDir, nodePath)
	if err != nil {
		return nil, err
	}
	plan.sources = (&sourceStore{configured: plan.configured.Sources, added: added}).list()
	values = file.Preferences.ApplyTo(values)
	content, err := encodePreferences(values, plan.configured.Preferences())
	if err != nil {
		return nil, err
	}
	plan.files[filepath.Join(dataDir, preferencesFile)] = content
	if plan.effective, err = plan.configured.WithPreferences(values); err != nil {
		return nil, err
	}
	plan.effective.DataDir = dataDir
	// 来源可能正好使用这台电脑上本程序的端口
	complete := *plan.effective
	complete.Sources = plan.sources
	return plan, complete.Validate()
}

func (plan *importPlan) addConfig(file transfer.File, present *settings.Settings, nodePath func(string) string) error {
	former, err := os.ReadFile(plan.configPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read the configuration file: %w", err)
	}
	original, err := settings.Parse(former, plan.configPath)
	if err != nil {
		return err
	}
	// 写成相对路径，以后移动整个文件夹时不用改
	content, err := transfer.Localize(file.Config, former, func(source string) string { return relativeTo(filepath.Dir(plan.configPath), nodePath(source)) })
	if err != nil {
		return err
	}
	if plan.configured, err = settings.Parse([]byte(content), plan.configPath); err != nil {
		return errors.Join(settings.ProblemTransferInvalid, err)
	}
	if !belongsToThisComputer(plan.configured, original, nodePath) {
		return settings.ProblemTransferInvalid
	}
	// 没有写在配置文件里的位置以正在使用的为准
	plan.configured.DataDir, plan.configured.Core = present.DataDir, present.Core
	if content == "" {
		plan.configured.ConfigPath = ""
		plan.files[plan.configPath] = nil
		return nil
	}
	plan.files[plan.configPath] = []byte(content)
	return nil
}

func relativeTo(directory, path string) string {
	relative, err := filepath.Rel(directory, path)
	if err != nil || strings.HasPrefix(relative, "..") {
		return path
	}
	return relative
}

// belongsToThisComputer 按解析之后的结果再确认一次：YAML 有多种写法能表示同一个键，只看文字会漏掉。
func belongsToThisComputer(imported, original *settings.Settings, nodePath func(string) string) bool {
	if imported.Core != original.Core || imported.DataDir != original.DataDir {
		return false
	}
	return !slices.ContainsFunc(imported.Sources, func(source settings.SourceSettings) bool {
		if source.Path != "" && source.Path != nodePath(source.Name) {
			return true
		}
		if source.Launch.Command == "" {
			return false
		}
		return !slices.ContainsFunc(original.Sources, func(candidate settings.SourceSettings) bool {
			return candidate.Name == source.Name && candidate.Launch.Command == source.Launch.Command && slices.Equal(candidate.Launch.Arguments, source.Launch.Arguments)
		})
	})
}

// addChoices 返回页面上添加的来源，其中的订阅文件换成这台电脑上的位置。
func (plan *importPlan) addChoices(file transfer.File, dataDir string, nodePath func(string) string) ([]settings.AddedSource, error) {
	for _, name := range choiceFiles {
		plan.files[filepath.Join(dataDir, name)] = file.Choices[name]
	}
	content := file.Choices[addedSourcesFile]
	if content == nil {
		return nil, nil
	}
	var added []settings.AddedSource
	if err := json.Unmarshal(content, &added); err != nil {
		return nil, settings.ProblemTransferInvalid
	}
	for i := range added {
		if added[i].Kind == settings.SourceKindFile {
			added[i].Value = nodePath(added[i].Name)
		}
	}
	encoded, err := json.MarshalIndent(added, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode sources: %w", err)
	}
	plan.files[filepath.Join(dataDir, addedSourcesFile)] = encoded
	return added, nil
}
