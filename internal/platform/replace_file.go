package platform

import "os"

// ReplaceFile 整体替换文件内容。先写临时文件再改名，中途退出或断电都不会留下不完整的文件。
func ReplaceFile(path string, content []byte) error {
	temporary := path + ".tmp"
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	if err == nil {
		err = file.Sync()
	}
	if closeError := file.Close(); err == nil {
		err = closeError
	}
	if err != nil {
		return err
	}
	return os.Rename(temporary, path)
}
