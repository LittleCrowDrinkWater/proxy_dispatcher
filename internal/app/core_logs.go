package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

const (
	// LogDirectory 是数据目录里存放日志的文件夹。
	LogDirectory = "logs"
	// coreLogLimit 是保留最近几次运行的内核日志。内核崩溃后可能连续重启几次，只留一份会丢掉崩溃时的
	coreLogLimit = 5
)

// archiveCoreLog 在内核启动之前移走上次的日志，否则会被清空，崩溃的原因就查不到了。
func archiveCoreLog(path, directory string) error {
	information, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && information.Size() == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	name := fmt.Sprintf("core_%s.log", information.ModTime().Format("20060102_150405"))
	if err := os.Rename(path, filepath.Join(directory, name)); err != nil {
		return err
	}
	archived, err := filepath.Glob(filepath.Join(directory, "core_[0-9]*_[0-9]*.log"))
	if err != nil {
		return err
	}
	slices.Sort(archived)
	for len(archived) > coreLogLimit {
		if err := os.Remove(archived[0]); err != nil {
			return err
		}
		archived = archived[1:]
	}
	return nil
}
