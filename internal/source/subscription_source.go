package source

import (
	"context"
	"fmt"
	"os"
	"strings"

	"proxy_dispatcher/internal/settings"
)

const updateIntervalSeconds = 24 * 60 * 60

// SubscriptionSource 把节点的解析和更新都交给 mihomo，本程序不解析节点参数。
type SubscriptionSource struct {
	configured settings.SourceSettings
	dataDir    string
}

func (subscription *SubscriptionSource) Name() string {
	return subscription.configured.Name
}

func (subscription *SubscriptionSource) Prepare(context.Context) (Contribution, error) {
	configured := subscription.configured
	provider := newFileProvider(configured)
	if configured.URL != "" {
		provider["type"] = "http"
		provider["url"] = configured.URL
		provider["interval"] = updateIntervalSeconds
		// 启动时各服务组都还没有可用出口，订阅只能直连下载
		provider["proxy"] = "DIRECT"
		return Contribution{Provider: provider}, createProviderDirectory(subscription.dataDir)
	}
	content := []byte(strings.Join(configured.Links, "\n") + "\n")
	if configured.Path != "" {
		var err error
		if content, err = os.ReadFile(configured.Path); err != nil {
			return Contribution{}, fmt.Errorf("read subscription file: %w", err)
		}
	}
	return Contribution{Provider: provider}, writeProviderFile(subscription.dataDir, configured.Name, content)
}
