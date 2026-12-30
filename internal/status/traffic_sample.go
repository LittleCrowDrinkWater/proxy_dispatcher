package status

import "time"

// TrafficSample 是一秒内的上传和下载字节数。
type TrafficSample struct {
	At       time.Time `json:"at"`
	Upload   int64     `json:"upload"`
	Download int64     `json:"download"`
}
