package status

import "time"

// Connection 是用户的程序经过代理入口建立的一条连接。
type Connection struct {
	ID string `json:"id"`
	// Host 是目标的域名，没有域名时是 IP
	Host    string `json:"host"`
	Port    string `json:"port"`
	Network string `json:"network"`
	Process string `json:"process"`
	Route
	StartedAt time.Time `json:"started_at"`
	Upload    int64     `json:"upload"`
	Download  int64     `json:"download"`
}
