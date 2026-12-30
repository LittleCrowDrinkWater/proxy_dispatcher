package monitor

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"proxy_dispatcher/internal/mihomo"
)

// useSlots 把检测槽位依次切到每一项对应的出口，再执行 work。各个槽位同时进行，刚从 mihomo 中消失的出口会跳过。
func useSlots[T any](ctx context.Context, monitor *Monitor, items []T, nameOf func(T) string, work func(port int, item T)) error {
	queue := make(chan T, len(items))
	for _, item := range items {
		queue <- item
	}
	close(queue)
	var (
		mutex    sync.Mutex
		group    sync.WaitGroup
		problems []error
	)
	for slot, port := range monitor.options.SlotPorts {
		group.Go(func() {
			for item := range queue {
				err := monitor.core.SelectOutlet(ctx, mihomo.ProbeSlotName(slot), nameOf(item))
				if errors.Is(err, mihomo.ErrOutletNotFound) {
					continue
				}
				if err != nil {
					mutex.Lock()
					problems = append(problems, fmt.Errorf("prepare probe slot: %w", err))
					mutex.Unlock()
					return
				}
				work(port, item)
			}
		})
	}
	group.Wait()
	// 中途取消时得到的失败结果不可信
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.Join(problems...)
}
