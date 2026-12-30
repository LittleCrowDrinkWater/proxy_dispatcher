package elevation

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"time"
)

const (
	hostStartTimeout = 15 * time.Second
	hostStopTimeout  = 8 * time.Second
	pingTimeout      = time.Second
	pingInterval     = 100 * time.Millisecond
)

// Core 是运行在宿主进程里的 mihomo，用法与直接启动的相同。
type Core struct {
	request Request
	dataDir string
	done    chan struct{}
	// exitError 只有在 done 关闭之后才有意义
	exitError error
}

// StartCore 通过 launch 启动宿主进程，并等它把 mihomo 运行起来。port 是一个空闲的本机端口。
func StartCore(ctx context.Context, dataDir string, port int, launch func(ctx context.Context) error) (*Core, error) {
	core := &Core{request: Request{Port: port, Secret: rand.Text()}, dataDir: dataDir, done: make(chan struct{})}
	if err := core.request.save(dataDir); err != nil {
		return nil, err
	}
	if err := core.launch(ctx, launch); err != nil {
		core.abandon()
		return nil, err
	}
	go func() {
		// 宿主被强制结束时 mihomo 也会一起结束，所以连接断开同样表示它已经退出
		core.exitError = core.request.call(context.Background(), http.MethodGet, waitPath)
		if core.exitError == nil {
			core.exitError = errors.New("the elevated core exited")
		}
		close(core.done)
	}()
	return core, nil
}

// abandon 放弃正在启动的宿主。先删除参数再要求停止：还没有打开端口的宿主会发现参数不在而自行退出，
// 已经打开端口的会收到要求。
func (core *Core) abandon() {
	_ = removeRequest(core.dataDir)
	ctx, cancel := context.WithTimeout(context.Background(), hostStopTimeout)
	defer cancel()
	_ = core.request.call(ctx, http.MethodPost, stopPath)
}

func (core *Core) launch(ctx context.Context, launch func(ctx context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, hostStartTimeout)
	defer cancel()
	if err := launch(ctx); err != nil {
		return err
	}
	for {
		pingContext, cancelPing := context.WithTimeout(ctx, pingTimeout)
		err := core.request.call(pingContext, http.MethodGet, pingPath)
		cancelPing()
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the core host did not start, see %s: %w", HostLogPath(core.dataDir), err)
		case <-time.After(pingInterval):
		}
	}
}

func (core *Core) Done() <-chan struct{} {
	return core.done
}

func (core *Core) ExitError() error {
	return core.exitError
}

// Stop 结束 mihomo 和宿主进程。宿主总是立即结束 mihomo，所以不使用等待时间。
func (core *Core) Stop(time.Duration) {
	select {
	case <-core.done:
	default:
		ctx, cancel := context.WithTimeout(context.Background(), hostStopTimeout)
		defer cancel()
		_ = core.request.call(ctx, http.MethodPost, stopPath)
		select {
		case <-core.done:
		case <-ctx.Done():
			return
		}
	}
	_ = removeRequest(core.dataDir)
}

// StopLeftover 结束上次异常退出后仍在运行的宿主，返回是否确实结束了一个。
func StopLeftover(dataDir string) (bool, error) {
	request, err := loadRequest(dataDir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	hasStopped := false
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), hostStopTimeout)
		defer cancel()
		hasStopped = request.call(ctx, http.MethodPost, stopPath) == nil
	}
	return hasStopped, removeRequest(dataDir)
}
