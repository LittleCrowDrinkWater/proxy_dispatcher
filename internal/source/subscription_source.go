package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"proxy_dispatcher/internal/settings"
)

const (
	updateInterval = 24 * time.Hour
	retryInterval  = 30 * time.Minute
	// 一个节点都没有时更着急
	emptyRetryInterval = 5 * time.Minute
)

var emptyNodeList = []byte("proxies: []\n")

// SubscriptionSource 读取订阅并检查是不是节点列表，节点的参数由 mihomo 解析。
//
// 除了 Fetch，其他方法都只能在主循环里调用。
type SubscriptionSource struct {
	configured settings.SourceSettings
	dataDir    string
	readOnly   bool
	downloader downloader
	now        func() time.Time

	nodes   []byte
	record  subscriptionRecord
	failure error

	nextDownload  time.Time
	isDownloading bool
	downloaded    chan downloadResult
}

type downloadResult struct {
	content Content
	err     error
}

func newSubscriptionSource(configured settings.SourceSettings, options Options) *SubscriptionSource {
	return &SubscriptionSource{
		configured: configured, dataDir: options.DataDir, readOnly: options.ReadOnly,
		downloader: downloader{entrance: options.Entrance}, now: time.Now, downloaded: make(chan downloadResult, 1),
	}
}

func (subscription *SubscriptionSource) Name() string {
	return subscription.configured.Name
}

func (subscription *SubscriptionSource) Contribution() Contribution {
	return Contribution{Provider: newFileProvider(subscription.configured)}
}

// Prepare 在下载过的情况下直接使用保存着的节点，不让启动等待网络。读取失败只是一条警告，其他来源仍然可以使用。
func (subscription *SubscriptionSource) Prepare(ctx context.Context) (Contribution, error) {
	contribution := subscription.Contribution()
	isRemote := subscription.configured.URL != ""
	hasCopy := subscription.loadCopy()
	if isRemote && (hasCopy || subscription.readOnly) {
		return contribution, nil
	}
	content, err := subscription.Fetch(ctx)
	if subscription.readOnly {
		if hasCopy || errors.Is(err, settings.ProblemNoNodes) {
			err = nil
		}
		return contribution, err
	}
	if err == nil {
		_, err = subscription.Apply(content)
		return contribution, err
	}
	_ = subscription.Fail(err)
	contribution.Warnings = append(contribution.Warnings, err.Error())
	if !hasCopy {
		subscription.nodes = emptyNodeList
		return contribution, writeProviderFile(subscription.dataDir, subscription.Name(), emptyNodeList)
	}
	return contribution, nil
}

// loadCopy 找出上次保存的节点，它们必须来自现在配置的这个订阅。
func (subscription *SubscriptionSource) loadCopy() bool {
	record := loadRecord(subscription.dataDir, subscription.Name())
	if record.Origin != originOf(subscription.configured) {
		return false
	}
	nodes, err := os.ReadFile(nodeFile(subscription.dataDir, subscription.Name()))
	if err != nil || !hasNodes(nodes) {
		return false
	}
	subscription.nodes, subscription.record = nodes, record
	subscription.nextDownload = record.UpdatedAt.Add(updateInterval)
	return true
}

// Fetch 读取最新的内容，不影响正在使用的节点。下载可能需要几十秒，可以和其他方法同时调用。
func (subscription *SubscriptionSource) Fetch(ctx context.Context) (Content, error) {
	configured := subscription.configured
	if configured.URL != "" {
		return subscription.downloader.download(ctx, configured.URL)
	}
	nodes := []byte(strings.Join(configured.Links, "\n") + "\n")
	if configured.Path != "" {
		var err error
		if nodes, err = os.ReadFile(configured.Path); err != nil {
			return Content{}, fmt.Errorf("%w: %w", settings.ProblemFileUnreadable, err)
		}
	}
	if !hasNodes(nodes) {
		return Content{}, settings.ProblemNoNodes
	}
	return Content{Nodes: nodes}, nil
}

// Hold 换用新的内容，但还不写进文件。
func (subscription *SubscriptionSource) Hold(content Content) {
	now := subscription.now()
	subscription.nodes, subscription.failure = content.Nodes, nil
	subscription.record = subscriptionRecord{Origin: originOf(subscription.configured), UpdatedAt: now, Usage: content.Usage}
	subscription.nextDownload = now.Add(updateInterval)
}

// Place 写好 mihomo 要读取的文件。
func (subscription *SubscriptionSource) Place() error {
	if err := writeProviderFile(subscription.dataDir, subscription.Name(), subscription.nodes); err != nil {
		return err
	}
	return subscription.record.save(subscription.dataDir, subscription.Name())
}

// Apply 换用新的内容，返回节点列表是否有变化。
func (subscription *SubscriptionSource) Apply(content Content) (bool, error) {
	hasChanged := !bytes.Equal(content.Nodes, subscription.nodes)
	subscription.Hold(content)
	return hasChanged, subscription.Place()
}

// Fail 记下更新失败的原因，和上次相同时返回空，避免反复写进日志。
func (subscription *SubscriptionSource) Fail(err error) error {
	interval := retryInterval
	if subscription.record.UpdatedAt.IsZero() {
		interval = emptyRetryInterval
	}
	subscription.nextDownload = subscription.now().Add(interval)
	isKnown := subscription.failure != nil && subscription.failure.Error() == err.Error()
	subscription.failure = err
	if isKnown {
		return nil
	}
	return err
}

// Refresh 跟随文件的变化，并定时更新在线的订阅。下载放到后台进行，完成之后的下一次调用才换用。
func (subscription *SubscriptionSource) Refresh(ctx context.Context) (bool, error) {
	if subscription.configured.URL != "" {
		return subscription.refreshRemote(ctx)
	}
	if subscription.configured.Path == "" {
		return false, nil
	}
	content, err := subscription.Fetch(ctx)
	if err != nil {
		return false, subscription.Fail(err)
	}
	if subscription.failure == nil && bytes.Equal(content.Nodes, subscription.nodes) {
		return false, nil
	}
	return subscription.Apply(content)
}

func (subscription *SubscriptionSource) refreshRemote(ctx context.Context) (bool, error) {
	select {
	case result := <-subscription.downloaded:
		subscription.isDownloading = false
		if result.err != nil {
			return false, subscription.Fail(result.err)
		}
		return subscription.Apply(result.content)
	default:
	}
	if !subscription.isDownloading && !subscription.now().Before(subscription.nextDownload) {
		subscription.isDownloading = true
		go func() {
			content, err := subscription.Fetch(context.WithoutCancel(ctx))
			subscription.downloaded <- downloadResult{content: content, err: err}
		}()
	}
	return false, nil
}

func (subscription *SubscriptionSource) Details() SubscriptionDetails {
	return SubscriptionDetails{UpdatedAt: subscription.record.UpdatedAt, Usage: subscription.record.Usage, Failure: subscription.failure}
}

// Discard 删除保存着的节点，用于来源被删除之后。
func Discard(dataDir, name string) error {
	return errors.Join(ignoreMissing(os.Remove(nodeFile(dataDir, name))), ignoreMissing(os.Remove(recordFile(dataDir, name))))
}

func ignoreMissing(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
