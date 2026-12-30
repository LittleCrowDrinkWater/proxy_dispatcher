package status

// Program 是设置页上关于程序自己的内容。
type Program struct {
	Version   string    `json:"version"`
	Autostart Autostart `json:"autostart"`
}
