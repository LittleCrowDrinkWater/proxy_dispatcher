package settings

// Problem 说明页面上填写的设置为什么不能使用，页面据此显示原因。
type Problem string

const (
	ProblemPortInvalid Problem = "port_invalid"
	ProblemPortsEqual  Problem = "ports_equal"
	// ProblemPortOfSource 表示端口属于配置里的其他代理客户端
	ProblemPortOfSource   Problem = "port_of_source"
	ProblemWebPortBlocked Problem = "web_port_blocked"
	// 端口正被其他程序使用，或者被 Windows 保留
	ProblemListenPortTaken Problem = "listen_port_taken"
	ProblemWebPortTaken    Problem = "web_port_taken"
	ProblemServerInvalid   Problem = "server_invalid"
	// ProblemGeoDatabaseMissing 表示下载 IP 数据库失败，还不能让国内网站直连
	ProblemGeoDatabaseMissing Problem = "geo_database_missing"
)

func (problem Problem) Error() string {
	return string(problem)
}
