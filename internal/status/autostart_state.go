package status

type AutostartState string

const (
	AutostartOff AutostartState = "off"
	AutostartOn  AutostartState = "on"
	// AutostartOther 表示登记的是另一份程序或者另一份配置，例如程序换了文件夹
	AutostartOther       AutostartState = "other"
	AutostartUnsupported AutostartState = "unsupported"
)
