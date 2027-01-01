package status

// UpdateProblem 说明为什么不能更新，页面据此显示原因。
type UpdateProblem string

const (
	// UpdateProblemSelfBuilt 表示正在运行的是自行编译的版本，不知道它比发布的新还是旧
	UpdateProblemSelfBuilt UpdateProblem = "update_self_built"
	// UpdateProblemUnreachable 表示经过代理和直连都打不开 GitHub
	UpdateProblemUnreachable UpdateProblem = "update_unreachable"
	UpdateProblemNoRelease   UpdateProblem = "update_no_release"
	// UpdateProblemNotNewer 表示要更新到的版本不比现在的新
	UpdateProblemNotNewer UpdateProblem = "update_not_newer"
	// UpdateProblemDamaged 表示下载的内容和校验值不一致，或者不是要的那个版本
	UpdateProblemDamaged UpdateProblem = "update_damaged"
	// UpdateProblemFolder 表示不能在程序所在的文件夹里写入
	UpdateProblemFolder UpdateProblem = "update_folder"
	// UpdateProblemIncompatible 表示新版本不能使用现在的设置
	UpdateProblemIncompatible UpdateProblem = "update_incompatible"
	// UpdateProblemReplacement 表示新版本没有换上，或者启动不了，已经换回原来的
	UpdateProblemReplacement UpdateProblem = "update_replacement"
)

func (problem UpdateProblem) Error() string {
	return string(problem)
}
