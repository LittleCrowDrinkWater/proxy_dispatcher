package status

import "time"

type Event struct {
	At      time.Time `json:"at"`
	Kind    EventKind `json:"kind"`
	Service string    `json:"service"`
	From    string    `json:"from"`
	To      string    `json:"to"`
	Reason  string    `json:"reason"`
	// EndedPin 表示手动选定的出口不能再用，已经恢复自动
	EndedPin bool `json:"ended_pin"`
}
