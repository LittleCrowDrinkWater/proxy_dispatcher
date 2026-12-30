package schedule

import (
	"time"

	"proxy_dispatcher/internal/probe"
)

// Tracker 保存每个出口的检测记录，不能并发使用。
type Tracker struct {
	statuses map[string]Status
}

func NewTracker() *Tracker {
	return &Tracker{statuses: make(map[string]Status)}
}

func (tracker *Tracker) Status(name string) Status {
	return tracker.statuses[name]
}

func (tracker *Tracker) RecordVerdict(name string, verdict probe.Verdict, now time.Time) {
	status := tracker.statuses[name]
	// 中间有一段时间没有检测，就不能算作连续正常或连续失败
	isContinuous := status.isFresh(now)
	if verdict == probe.VerdictHealthy {
		if status.Verdict != probe.VerdictHealthy || !isContinuous {
			status.HealthySince = now
		}
		status.Failures = 0
	} else {
		if !isContinuous {
			status.Failures = 0
		}
		status.Failures++
		status.HealthySince = time.Time{}
		status.record = status.record.add(now)
	}
	status.Verdict = verdict
	status.CheckedAt = now
	tracker.statuses[name] = status
}

// ForgetFailures 清除失败的次数和故障记录，让出口重新接受检测。
func (tracker *Tracker) ForgetFailures(name string) {
	status := tracker.statuses[name]
	status.Failures = 0
	status.record = nil
	tracker.statuses[name] = status
}

// Restore 恢复之前取出的记录，用于事后才发现检测结果不可信的时候。
func (tracker *Tracker) Restore(name string, status Status) {
	tracker.statuses[name] = status
}

func (tracker *Tracker) RecordConfirmation(name string, now time.Time) {
	status := tracker.statuses[name]
	status.ConfirmedAt = now
	tracker.statuses[name] = status
}

// RecordResponse 记录经出口打开一个检测网站的用时。
func (tracker *Tracker) RecordResponse(name string, response time.Duration, now time.Time) {
	status := tracker.statuses[name]
	if !status.isFresh(now) {
		status.responses = nil
	}
	status.responses = status.responses.add(response, responseLimit)
	tracker.statuses[name] = status
}

// RecordLoad 记录下载用时，零表示没有测出来。
func (tracker *Tracker) RecordLoad(name string, load time.Duration, now time.Time) {
	status := tracker.statuses[name]
	status.Load = load
	status.LoadedAt = now
	tracker.statuses[name] = status
}

func (tracker *Tracker) RecordPartial(name string, isPartial bool) {
	status := tracker.statuses[name]
	status.IsPartial = isPartial
	tracker.statuses[name] = status
}

// RecordDelay 记录测得的延迟，零表示没有响应。
func (tracker *Tracker) RecordDelay(name string, delay time.Duration, now time.Time) {
	status := tracker.statuses[name]
	status.samples = status.samples.add(delay, SampleLimit)
	status.Delay = status.samples.typical()
	status.ScreenedAt = now
	tracker.statuses[name] = status
}
