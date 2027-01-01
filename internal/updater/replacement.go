package updater

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	// 杀毒软件可能正在扫描刚刚解压的文件，这时不能改名
	renameTimeout  = 15 * time.Second
	renameInterval = 200 * time.Millisecond
)

// replacement 把新的文件换上去，并记下每一步，以便换回来。
type replacement struct {
	files                  []string
	next, previous, target string
	// replaced 和 added 是已经换上的文件，前者原来就有
	replaced, added []string
}

func (replacement *replacement) apply() error {
	for _, file := range replacement.files {
		target, kept := filepath.Join(replacement.target, file), filepath.Join(replacement.previous, file)
		if err := errors.Join(os.MkdirAll(filepath.Dir(target), 0o755), os.MkdirAll(filepath.Dir(kept), 0o755)); err != nil {
			return err
		}
		switch err := rename(target, kept); {
		case err == nil:
			replacement.replaced = append(replacement.replaced, file)
		case !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("move the former %s: %w", file, err)
		}
		if err := rename(filepath.Join(replacement.next, file), target); err != nil {
			return fmt.Errorf("install %s: %w", file, err)
		}
		if !slices.Contains(replacement.replaced, file) {
			replacement.added = append(replacement.added, file)
		}
	}
	return nil
}

// undo 换回原来的文件。某个文件失败时继续处理其他的，尽量多恢复一些。
func (replacement *replacement) undo() error {
	var failures []error
	for _, file := range replacement.added {
		failures = append(failures, os.Remove(filepath.Join(replacement.target, file)))
	}
	for _, file := range replacement.replaced {
		failures = append(failures, rename(filepath.Join(replacement.previous, file), filepath.Join(replacement.target, file)))
	}
	return errors.Join(failures...)
}

func rename(from, to string) error {
	for deadline := time.Now().Add(renameTimeout); ; time.Sleep(renameInterval) {
		err := os.Rename(from, to)
		if err == nil || errors.Is(err, fs.ErrNotExist) || time.Now().After(deadline) {
			return err
		}
	}
}
