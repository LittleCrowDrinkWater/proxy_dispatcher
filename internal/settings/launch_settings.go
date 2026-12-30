package settings

// LaunchSettings 说明客户端没有运行时怎样启动它。Command 为空表示不由本程序启动。
type LaunchSettings struct {
	Command   string   `yaml:"command"`
	Arguments []string `yaml:"arguments"`
}
