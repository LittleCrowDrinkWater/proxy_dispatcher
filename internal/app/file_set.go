package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"proxy_dispatcher/internal/platform"
)

// fileSet 是一组文件的内容，键是完整路径，值为空表示没有这个文件。
type fileSet map[string][]byte

// present 返回这些文件现在的内容。
func (files fileSet) present() (fileSet, error) {
	present := make(fileSet)
	for path := range files {
		content, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("read the present settings: %w", err)
		}
		present[path] = content
	}
	return present, nil
}

func (files fileSet) write() error {
	for path, content := range files {
		if err := writeOrRemove(path, content); err != nil {
			return err
		}
	}
	return nil
}

// copyTo 把内容另存在一个文件夹里。没有内容时不建立文件夹，返回假。
func (files fileSet) copyTo(directory string) (bool, error) {
	hasContent := false
	for path, content := range files {
		if content == nil {
			continue
		}
		name := filepath.Base(path)
		if filepath.Base(filepath.Dir(path)) == importedNodes {
			name = filepath.Join(importedNodes, name)
		}
		if err := writeOrRemove(filepath.Join(directory, name), content); err != nil {
			return hasContent, err
		}
		hasContent = true
	}
	return hasContent, nil
}

func writeOrRemove(path string, content []byte) error {
	if content == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove a former setting: %w", err)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create a directory for the settings: %w", err)
	}
	if err := platform.ReplaceFile(path, content); err != nil {
		return fmt.Errorf("write the settings: %w", err)
	}
	return nil
}
