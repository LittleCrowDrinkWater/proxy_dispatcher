package status

import "time"

type LogEntry struct {
	// Sequence 从 1 开始递增，页面用它只取新增的部分
	Sequence int64     `json:"sequence"`
	At       time.Time `json:"at"`
	Level    LogLevel  `json:"level"`
	Origin   LogOrigin `json:"origin"`
	Text     string    `json:"text"`
}
