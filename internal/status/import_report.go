package status

// ImportReport 说明导入其他电脑的设置之后，还有哪些来源需要用户处理。
type ImportReport struct {
	// StaticSources 的节点来自原来那台电脑上的文件，以后不会自动更新
	StaticSources []string `json:"static_sources"`
	// ProgramSources 要先在这台电脑上打开对应的代理软件才能使用
	ProgramSources []string `json:"program_sources"`
	// BackupDirectory 保存着原来的设置，原来没有设置时为空
	BackupDirectory string `json:"backup_directory"`
}
