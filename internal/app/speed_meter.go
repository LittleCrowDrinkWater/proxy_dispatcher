package app

import (
	"context"
	"errors"
	"maps"
	"sync"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/status"
)

// speedMeasureTimeout 包括等前面几个测完的时间，用户可能一次点了好几个。
const speedMeasureTimeout = 55 * time.Second

// speedMeter 依次测量出口的下载速度。它独占一个检测槽位，所以不耽误正在进行的检测和切换。
type speedMeter struct {
	slot, port int
	// turn 里有内容时表示正在测量，同时测几个会互相争抢带宽
	turn    chan struct{}
	mutex   sync.Mutex
	results map[string]status.OutletSpeed
}

func newSpeedMeter() *speedMeter {
	return &speedMeter{turn: make(chan struct{}, 1), results: make(map[string]status.OutletSpeed)}
}

func (meter *speedMeter) current() map[string]status.OutletSpeed {
	meter.mutex.Lock()
	defer meter.mutex.Unlock()
	return maps.Clone(meter.results)
}

func (meter *speedMeter) record(outletName string, speed int64) {
	meter.mutex.Lock()
	defer meter.mutex.Unlock()
	meter.results[outletName] = status.OutletSpeed{BitsPerSecond: speed, MeasuredAt: time.Now()}
}

// MeasureSpeed 经出口下载约 5 MB 测量速度，结果出现在 Snapshot 里。
func (dispatcher *Dispatcher) MeasureSpeed(ctx context.Context, outletName string) error {
	if !dispatcher.isReady() {
		return status.ErrNotReady
	}
	ctx, cancel := context.WithTimeout(ctx, speedMeasureTimeout)
	defer cancel()
	meter := dispatcher.speeds
	select {
	case meter.turn <- struct{}{}:
	case <-ctx.Done():
		return status.ErrSpeedUnknown
	}
	defer func() { <-meter.turn }()
	err := dispatcher.controller.SelectOutlet(ctx, mihomo.ProbeSlotName(meter.slot), outletName)
	if errors.Is(err, mihomo.ErrOutletNotFound) {
		return status.ErrUnknownOutlet
	}
	if err != nil {
		return err
	}
	speed := probe.NewProber(dispatcher.targets).MeasureSpeed(ctx, meter.port)
	if speed == 0 {
		return status.ErrSpeedUnknown
	}
	meter.record(outletName, speed)
	dispatcher.logger.Info("measured the speed", "outlet", outletName, "megabits_per_second", speed/1e6)
	return nil
}
