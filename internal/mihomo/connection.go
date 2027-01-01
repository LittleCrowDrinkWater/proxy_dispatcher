package mihomo

import (
	"strings"
	"time"
)

// Connection 是 mihomo 正在转发的一条连接。
type Connection struct {
	ID       string             `json:"id"`
	Metadata ConnectionMetadata `json:"metadata"`
	Upload   int64              `json:"upload"`
	Download int64              `json:"download"`
	Start    time.Time          `json:"start"`
	// Chains 的第一个是实际使用的出口，最后一个是规则选中的策略组
	Chains      []string `json:"chains"`
	Rule        string   `json:"rule"`
	RulePayload string   `json:"rulePayload"`
}

// IsProbe 表示连接来自检测端口，不是用户的流量。
func (connection Connection) IsProbe() bool {
	return strings.HasPrefix(connection.Metadata.InboundName, probeListenerPrefix)
}

// IsInternal 表示连接是 mihomo 自己发起的，例如经过代理查询域名。
func (connection Connection) IsInternal() bool {
	return connection.Metadata.Type == "Inner"
}

// Route 返回连接所属的服务和实际使用的出口，命中固定直连的规则时服务为空。
func (connection Connection) Route() (service, outletName string) {
	if len(connection.Chains) == 0 {
		return "", ""
	}
	return serviceOfGroup(connection.Chains[len(connection.Chains)-1]), publicOutletName(connection.Chains[0])
}
