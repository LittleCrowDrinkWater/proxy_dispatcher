package mihomo

import "path/filepath"

type ProcessOptions struct {
	CorePath   string
	DataDir    string
	ConfigPath string
	LogPath    string
	RecordPath string
	// IsHidden 用于没有控制台的父进程，否则会弹出控制台窗口
	IsHidden bool
}

func NewProcessOptions(corePath, dataDir string) ProcessOptions {
	return ProcessOptions{
		CorePath:   corePath,
		DataDir:    dataDir,
		ConfigPath: filepath.Join(dataDir, "core_config.yaml"),
		LogPath:    filepath.Join(dataDir, "core.log"),
		RecordPath: filepath.Join(dataDir, "core_process.json"),
	}
}
