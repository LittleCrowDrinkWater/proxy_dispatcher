package mihomo

import "fmt"

// StatusError 是控制接口返回的错误应答。
type StatusError struct {
	Method  string
	Path    string
	Status  int
	Message string
}

func (failure *StatusError) Error() string {
	return fmt.Sprintf("controller %s %s returned %d: %s", failure.Method, failure.Path, failure.Status, failure.Message)
}
