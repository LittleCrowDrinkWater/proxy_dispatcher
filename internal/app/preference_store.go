package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/settings"
)

// preferenceStore 把配置文件和用户在页面上修改过的设置合在一起。只保存和配置文件不同的部分，其余继续跟随配置文件。
type preferenceStore struct {
	path       string
	configured *settings.Settings
	// effective 是合并之后实际使用的设置
	effective *settings.Settings
	// failure 说明保存的设置为什么没有使用
	failure error
}

// loadPreferences 总能返回可以使用的设置：保存的内容有问题时只用配置文件，否则用户连页面都打不开，没有办法改正。
func loadPreferences(path string, configured *settings.Settings) *preferenceStore {
	store := &preferenceStore{path: path, configured: configured, effective: configured}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return store
	}
	values := configured.Preferences()
	if err == nil {
		err = json.Unmarshal(content, &values)
	}
	var merged *settings.Settings
	if err == nil {
		merged, err = configured.WithPreferences(values)
	}
	if err != nil {
		store.failure = fmt.Errorf("the settings saved on the page are not used: %w", err)
		return store
	}
	store.effective = merged
	return store
}

// save 在下次启动时生效。
func (store *preferenceStore) save(values settings.Preferences) error {
	content, err := encodePreferences(values, store.configured.Preferences())
	if err != nil {
		return err
	}
	if err := platform.ReplaceFile(store.path, content); err != nil {
		return fmt.Errorf("save the settings: %w", err)
	}
	return nil
}

// encodePreferences 只保留和 original 不同的部分。
func encodePreferences(values, original settings.Preferences) ([]byte, error) {
	changed, err := differences(values, original)
	if err != nil {
		return nil, fmt.Errorf("encode the settings: %w", err)
	}
	content, err := json.MarshalIndent(changed, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode the settings: %w", err)
	}
	return content, nil
}

func differences(values, original settings.Preferences) (map[string]json.RawMessage, error) {
	changed, err := fieldsOf(values)
	if err != nil {
		return nil, err
	}
	unchanged, err := fieldsOf(original)
	if err != nil {
		return nil, err
	}
	for name, value := range unchanged {
		if bytes.Equal(changed[name], value) {
			delete(changed, name)
		}
	}
	return changed, nil
}

func fieldsOf(values settings.Preferences) (map[string]json.RawMessage, error) {
	content, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	return fields, json.Unmarshal(content, &fields)
}
