package status

type EventKind string

const (
	EventSwitched EventKind = "switched"
	EventRestored EventKind = "restored"
	// EventPinned 表示用户手动选定了出口，EventReleased 表示用户恢复自动
	EventPinned      EventKind = "pinned"
	EventReleased    EventKind = "released"
	EventRejected    EventKind = "rejected"
	EventDisappeared EventKind = "disappeared"
	EventOffline     EventKind = "offline"
	EventOnline      EventKind = "online"
)
