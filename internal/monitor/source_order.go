package monitor

import (
	"cmp"
	"slices"
	"time"

	"proxy_dispatcher/internal/outlet"
)

// ReorderSources 改变来源的优先顺序，为空时恢复各服务配置里的顺序。
// 自动选择的服务在下一轮检测时换到更靠前的来源，用户固定的服务不受影响。
func (monitor *Monitor) ReorderSources(order []string) {
	if slices.Equal(monitor.options.SourceOrder, order) {
		return
	}
	previous := monitor.options.SourceOrder
	monitor.options.SourceOrder = slices.Clone(order)
	monitor.refreshCandidates()
	for _, service := range monitor.services {
		isSame := slices.EqualFunc(arrange(service.selectors, previous), arrange(service.selectors, order), func(left, right outlet.Selector) bool { return left.Source == right.Source })
		if isSame {
			continue
		}
		service.isReordered = true
		// 之前没有搜到合适的出口，不代表新的顺序下也没有
		service.futileSearchAt = time.Time{}
	}
	monitor.logger.Info("changed the order of sources", "order", order)
	monitor.publish(0)
}

// arrange 按来源的顺序重新排列选择器，同一来源的先后不变。直连不是来源，留在配置里的位置上。
func arrange(selectors []outlet.Selector, order []string) []outlet.Selector {
	if len(order) == 0 {
		return selectors
	}
	isDirect := func(selector outlet.Selector) bool { return selector.Source == outlet.DirectName }
	rank := func(selector outlet.Selector) int {
		if index := slices.Index(order, selector.Source); index >= 0 {
			return index
		}
		return len(order)
	}
	sorted := slices.DeleteFunc(slices.Clone(selectors), isDirect)
	slices.SortStableFunc(sorted, func(left, right outlet.Selector) int { return cmp.Compare(rank(left), rank(right)) })
	arranged := slices.Clone(selectors)
	next := 0
	for i, selector := range arranged {
		if !isDirect(selector) {
			arranged[i] = sorted[next]
			next++
		}
	}
	return arranged
}
