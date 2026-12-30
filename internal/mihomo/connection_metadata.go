package mihomo

import "cmp"

type ConnectionMetadata struct {
	Network         string `json:"network"`
	Host            string `json:"host"`
	SniffedHost     string `json:"sniffHost"`
	DestinationIP   string `json:"destinationIP"`
	DestinationPort string `json:"destinationPort"`
	SourcePort      string `json:"sourcePort"`
	InboundName     string `json:"inboundName"`
	Process         string `json:"process"`
}

// Target 返回目标的域名，没有域名时返回 IP。
func (metadata ConnectionMetadata) Target() string {
	return cmp.Or(metadata.Host, metadata.SniffedHost, metadata.DestinationIP)
}
