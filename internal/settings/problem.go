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

// 以下是在页面上添加和更新来源时的问题。
const (
	ProblemSourceNameInvalid Problem = "source_name_invalid"
	ProblemSourceNameTaken   Problem = "source_name_taken"
	ProblemTooManySources    Problem = "too_many_sources"
	// ProblemSourceConfigured 表示来源写在配置文件里，不能在页面上修改
	ProblemSourceConfigured  Problem = "source_configured"
	ProblemSourceUnknown     Problem = "source_unknown"
	ProblemSourceKindInvalid Problem = "source_kind_invalid"
	ProblemAddressInvalid    Problem = "address_invalid"
	ProblemPathInvalid       Problem = "path_invalid"
	ProblemFileUnreadable    Problem = "file_unreadable"
	ProblemEndpointInvalid   Problem = "endpoint_invalid"
	// ProblemEndpointLoop 表示填写的是本程序自己的端口
	ProblemEndpointLoop      Problem = "endpoint_loop"
	ProblemClientUnreachable Problem = "client_unreachable"
	// ProblemServerUnreachable 表示直连和经过代理都连不上订阅的服务器
	ProblemServerUnreachable Problem = "server_unreachable"
	// ProblemServerRefused 表示服务器有应答，但没有给出订阅，常见的原因是地址已经失效
	ProblemServerRefused Problem = "server_refused"
	ProblemNoNodes       Problem = "no_nodes"
	// ProblemSourceNeeded 表示有服务只能自动选择这个来源，删除之后它会一直拒绝请求
	ProblemSourceNeeded Problem = "source_needed"
)

// 以下是导入其他电脑的设置时的问题。
const (
	// ProblemTransferInvalid 表示文件不是本程序导出的，内容有问题，或者来自更新的版本
	ProblemTransferInvalid Problem = "transfer_invalid"
	ProblemTransferExpired Problem = "transfer_expired"
)

func (problem Problem) Error() string {
	return string(problem)
}
