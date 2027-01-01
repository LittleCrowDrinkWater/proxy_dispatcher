package updater

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"proxy_dispatcher/internal/status"
)

const (
	// packageFolder 是下载包里唯一的文件夹，scripts/build_release.ps1 按这个名称生成
	packageFolder = "proxy_dispatcher"
	unpackedLimit = 500 << 20
)

// unpack 把下载包里的文件放到 directory，去掉最外层的文件夹。返回各个文件的相对位置。
func unpack(archivePath, directory string) ([]string, error) {
	archive, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", status.UpdateProblemDamaged, err)
	}
	defer archive.Close()
	var files []string
	remaining := int64(unpackedLimit)
	for _, entry := range archive.File {
		// Windows PowerShell 生成的压缩包用反斜杠分隔
		name := strings.ReplaceAll(entry.Name, `\`, "/")
		if strings.HasSuffix(name, "/") {
			continue
		}
		relative, isInside := strings.CutPrefix(name, packageFolder+"/")
		if !isInside || path.Clean(relative) != relative || !filepath.IsLocal(filepath.FromSlash(relative)) {
			return nil, fmt.Errorf("%w: unexpected file %q", status.UpdateProblemDamaged, entry.Name)
		}
		written, err := unpackFile(entry, filepath.Join(directory, filepath.FromSlash(relative)), remaining)
		if err != nil {
			return nil, err
		}
		remaining -= written
		files = append(files, filepath.FromSlash(relative))
	}
	return files, nil
}

func unpackFile(entry *zip.File, target string, limit int64) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 0, fmt.Errorf("%w: %w", status.UpdateProblemFolder, err)
	}
	content, err := entry.Open()
	if err != nil {
		return 0, fmt.Errorf("%w: %w", status.UpdateProblemDamaged, err)
	}
	defer content.Close()
	file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o755)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", status.UpdateProblemFolder, err)
	}
	written, err := io.Copy(file, io.LimitReader(content, limit+1))
	if closeError := file.Close(); err == nil {
		err = closeError
	}
	if err != nil {
		return 0, fmt.Errorf("%w: unpack %s: %w", status.UpdateProblemDamaged, entry.Name, err)
	}
	if written > limit {
		return 0, fmt.Errorf("%w: the files are too large", status.UpdateProblemDamaged)
	}
	return written, nil
}
