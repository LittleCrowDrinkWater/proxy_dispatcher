package status

// UpdateStage 是更新所处的阶段。
type UpdateStage string

const (
	UpdateIdle        UpdateStage = "idle"
	UpdateDownloading UpdateStage = "downloading"
	// UpdateChecking 表示正在解压，并用新版本检查现在的设置
	UpdateChecking UpdateStage = "checking"
	// UpdateReplacing 表示本程序马上退出，由新版本接替
	UpdateReplacing UpdateStage = "replacing"
)
