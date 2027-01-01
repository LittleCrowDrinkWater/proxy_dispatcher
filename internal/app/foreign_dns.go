package app

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"proxy_dispatcher/internal/mihomo"
)

const (
	domainDatabaseTimeout    = 2 * time.Minute
	domainDatabaseRetryDelay = 15 * time.Second
	domainDatabaseRetryLimit = 10 * time.Minute
)

// wantsForeignDNS 表示用户要求经过代理查询国外域名。关闭国内直连时不需要：那时本机不查询国外域名，由节点查询。
func (dispatcher *Dispatcher) wantsForeignDNS() bool {
	return dispatcher.settings.ForeignDNSViaProxy && dispatcher.coreInput.ChinaDirect
}

// foreignDNS 在缺少域名名单时返回空。没有名单就分不清国内网站，节点全部失效时国内网站也会跟着打不开。
func (dispatcher *Dispatcher) foreignDNS() []string {
	if !dispatcher.wantsForeignDNS() || !dispatcher.domainDatabase.Exists(dispatcher.settings.DataDir) {
		return nil
	}
	return mihomo.ForeignDNSServers
}

// obtainDomainDatabase 在代理可用之后再下载缺少的域名名单，下载到就马上使用。启动时下载的话，直连多半连不上 GitHub，要等到超时才能上网。
func (dispatcher *Dispatcher) obtainDomainDatabase(ctx context.Context) {
	transport := &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: localAddress(dispatcher.settings.ListenPort)})}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: domainDatabaseTimeout}
	for delay := dispatcher.databaseRetryDelay; ; delay = min(delay*2, domainDatabaseRetryLimit) {
		if sleep(ctx, delay) != nil {
			return
		}
		err := dispatcher.domainDatabase.Download(ctx, client, dispatcher.settings.DataDir)
		if err == nil {
			break
		}
		dispatcher.logger.Info("the list of domains is not available yet, foreign domains are still resolved directly", "error", err)
	}
	if err := dispatcher.execute(ctx, dispatcher.adoptForeignDNS); err != nil && ctx.Err() == nil {
		dispatcher.logger.Warn("foreign domains are still resolved directly", "error", err)
	}
}

func (dispatcher *Dispatcher) adoptForeignDNS(ctx context.Context) error {
	dispatcher.coreInput.ForeignDNS = dispatcher.foreignDNS()
	if err := dispatcher.reloadCore(ctx); err != nil {
		dispatcher.coreInput.ForeignDNS = nil
		return errors.Join(err, dispatcher.writeConfig(), dispatcher.monitor.Reapply(context.WithoutCancel(ctx)))
	}
	dispatcher.logger.Info("foreign domains are now resolved through the proxy")
	return dispatcher.monitor.Reapply(ctx)
}

// checkConfig 在域名名单损坏时删除它并改用直接查询，否则整份配置都不能用，代理无法启动。
func (dispatcher *Dispatcher) checkConfig(ctx context.Context) error {
	check := func() error {
		checkContext, cancel := context.WithTimeout(ctx, configCheckTimeout)
		defer cancel()
		return mihomo.CheckConfig(checkContext, dispatcher.options)
	}
	failure := check()
	if failure == nil || len(dispatcher.coreInput.ForeignDNS) == 0 || ctx.Err() != nil {
		return failure
	}
	dispatcher.coreInput.ForeignDNS = nil
	if err := dispatcher.writeConfig(); err != nil {
		return err
	}
	if check() != nil {
		return failure
	}
	dispatcher.logger.Warn("the list of domains is damaged and will be downloaded again", "error", failure)
	return dispatcher.domainDatabase.Remove(dispatcher.settings.DataDir)
}
