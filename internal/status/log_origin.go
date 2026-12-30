package status

type LogOrigin string

const (
	LogFromCore       LogOrigin = "core"
	LogFromDispatcher LogOrigin = "dispatcher"
)
