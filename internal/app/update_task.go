package app

import (
	"errors"
	"sync"

	"proxy_dispatcher/internal/status"
)

// updateTask 记录更新的进度，同时只进行一次更新。
type updateTask struct {
	mutex sync.Mutex
	state status.Update
	// requests 收到的是要更新到的版本
	requests chan string
}

func newUpdateTask() *updateTask {
	return &updateTask{state: status.Update{Stage: status.UpdateIdle}, requests: make(chan string, 1)}
}

func (task *updateTask) current() status.Update {
	task.mutex.Lock()
	defer task.mutex.Unlock()
	return task.state
}

func (task *updateTask) begin(version string) bool {
	task.mutex.Lock()
	defer task.mutex.Unlock()
	if task.state.Stage != status.UpdateIdle {
		return false
	}
	task.state = status.Update{Stage: status.UpdateDownloading, Version: version}
	task.requests <- version
	return true
}

func (task *updateTask) enter(stage status.UpdateStage) {
	task.mutex.Lock()
	defer task.mutex.Unlock()
	task.state.Stage = stage
}

func (task *updateTask) report(received, total int64) {
	task.mutex.Lock()
	defer task.mutex.Unlock()
	task.state.Received, task.state.Total = received, total
	if received == total {
		task.state.Stage = status.UpdateChecking
	}
}

func (task *updateTask) fail(err error) {
	task.mutex.Lock()
	defer task.mutex.Unlock()
	problem, isKnown := errors.AsType[status.UpdateProblem](err)
	if !isKnown {
		problem = status.UpdateProblemReplacement
	}
	task.state = status.Update{Stage: status.UpdateIdle, Version: task.state.Version, Problem: problem, Reason: err.Error()}
}
