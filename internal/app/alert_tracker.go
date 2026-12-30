package app

import "time"

// alertRepeatInterval 限制同一件事多久提醒一次，时好时坏的节点不能让通知弹个不停。
const alertRepeatInterval = time.Hour

// alertTracker 决定什么时候提醒用户，同一件事解决之前只提醒一次。
type alertTracker struct {
	// since 是还没有解决的事情开始的时间
	since map[string]time.Time
	// notified 是上次提醒的时间
	notified map[string]time.Time
}

func newAlertTracker() *alertTracker {
	return &alertTracker{since: make(map[string]time.Time), notified: make(map[string]time.Time)}
}

// due 返回现在应该提醒的事，alerts 是当前存在的全部。
func (tracker *alertTracker) due(alerts []alert, now time.Time) []alert {
	since := make(map[string]time.Time, len(alerts))
	var due []alert
	for _, current := range alerts {
		started, isKnown := tracker.since[current.subject]
		if !isKnown {
			started = now
		}
		since[current.subject] = started
		notified, wasNotified := tracker.notified[current.subject]
		isRepeated := wasNotified && (!notified.Before(started) || now.Sub(notified) < alertRepeatInterval)
		if now.Sub(started) >= current.patience && !isRepeated {
			tracker.notified[current.subject] = now
			due = append(due, current)
		}
	}
	tracker.since = since
	return due
}
