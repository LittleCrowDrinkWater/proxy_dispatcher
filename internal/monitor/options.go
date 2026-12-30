package monitor

import "proxy_dispatcher/internal/status"

type Options struct {
	SlotPorts []int
	Sites     []string
	// ScreenURL 用于批量测延迟，只影响候选的排序，不作为可用的依据
	ScreenURL string
	Timing    Timing
	// SourceOrder 是用户调整过的来源顺序，为空时使用各服务配置里的顺序
	SourceOrder []string
	// Events 是上次运行留下的切换记录，从新到旧排列
	Events []status.Event
	// ControlIsTrusted 返回直连流量当前是否真的直连
	ControlIsTrusted func() bool
	// OnSelect 在需要保存的选择发生变化时调用
	OnSelect func(service string, selection Selection)
	OnUpdate func(snapshot status.Snapshot)
}
