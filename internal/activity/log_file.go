package activity

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// LogFile 把日志写进文件，写满之后换新文件，只保留上一份。
type LogFile struct {
	mutex        sync.Mutex
	path         string
	previousPath string
	limit        int64
	size         int64
	file         *os.File
}

// OpenLogFile 接着已有的内容写。上一份的文件名以 _previous 结尾。
func OpenLogFile(path string, limit int64) (*LogFile, error) {
	extension := filepath.Ext(path)
	opened := &LogFile{path: path, previousPath: strings.TrimSuffix(path, extension) + "_previous" + extension, limit: limit}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create the log directory: %w", err)
	}
	return opened, opened.open()
}

// Write 不返回错误：磁盘写满时，同一条日志仍然要能写到控制台。
func (logFile *LogFile) Write(content []byte) (int, error) {
	logFile.mutex.Lock()
	defer logFile.mutex.Unlock()
	if logFile.file != nil && logFile.size > 0 && logFile.size+int64(len(content)) > logFile.limit {
		logFile.replace()
	}
	if logFile.file != nil {
		written, _ := logFile.file.Write(content)
		logFile.size += int64(written)
	}
	return len(content), nil
}

// Close 之后写入的内容会丢弃。
func (logFile *LogFile) Close() error {
	logFile.mutex.Lock()
	defer logFile.mutex.Unlock()
	if logFile.file == nil {
		return nil
	}
	err := logFile.file.Close()
	logFile.file = nil
	return err
}

func (logFile *LogFile) replace() {
	_ = logFile.file.Close()
	// 用户正用别的程序打开它时改不了名，这时接着写，下次写满再试
	renamed := os.Rename(logFile.path, logFile.previousPath)
	_ = logFile.open()
	if renamed != nil {
		logFile.size = 0
	}
}

func (logFile *LogFile) open() error {
	logFile.file, logFile.size = nil, 0
	file, err := os.OpenFile(logFile.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open the log file: %w", err)
	}
	information, err := file.Stat()
	if err != nil {
		file.Close()
		return fmt.Errorf("read the size of the log file: %w", err)
	}
	logFile.file, logFile.size = file, information.Size()
	return nil
}
