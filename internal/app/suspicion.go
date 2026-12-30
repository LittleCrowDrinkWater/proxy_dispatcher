package app

import (
	"context"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/outlet"
)

const (
	stallCheckInterval = 3 * time.Second
	// 正常的网站很快就会有应答，发出请求后这么久还没有收到任何数据就算停滞
	stalledAfter = 3 * time.Second
	// 更早的连接只是客户端还没有放弃，不能反映现在的情况
	stalledUntil = 30 * time.Second
	// 只有一个网站停滞，多半是网站自己的问题
	stalledHosts = 2

	// 有的网站一直连不上，会不停地触发，所以限制提前检测的频率
	earlyCheckInterval = 30 * time.Second
)

// suspect 在用户的连接经一个服务失败时要求尽快检测，不等原定的时间。正在使用直连的服务除外，
// 离开内网之后访问内网地址总是失败。
func (dispatcher *Dispatcher) suspect(service string) {
	snapshot := dispatcher.published.Load()
	if snapshot == nil {
		return
	}
	for _, described := range snapshot.Services {
		if described.Name == service && described.Current != "" && described.Current != outlet.DirectName {
			select {
			case dispatcher.suspicions <- service:
			default:
			}
		}
	}
}

// watchStalledConnections 发现没有应答的连接。有的客户端先接受连接再去连目标，
// 节点失效时 mihomo 看到的是连接成功，日志里没有任何错误。
func (dispatcher *Dispatcher) watchStalledConnections(ctx context.Context) {
	for sleep(ctx, stallCheckInterval) == nil {
		connections, err := dispatcher.userConnections(ctx)
		if err != nil {
			continue
		}
		for _, service := range stalledServices(connections, time.Now()) {
			dispatcher.suspect(service)
		}
	}
}

func stalledServices(connections []mihomo.Connection, now time.Time) []string {
	hosts := make(map[string]map[string]struct{})
	var stalled []string
	for _, connection := range connections {
		service, _ := connection.Route()
		age := now.Sub(connection.Start)
		hasNoAnswer := connection.Metadata.Network == "tcp" && connection.Upload > 0 && connection.Download == 0
		if service == "" || !hasNoAnswer || age < stalledAfter || age > stalledUntil {
			continue
		}
		if hosts[service] == nil {
			hosts[service] = make(map[string]struct{})
		}
		before := len(hosts[service])
		hosts[service][connection.Metadata.Target()] = struct{}{}
		if before < stalledHosts && len(hosts[service]) == stalledHosts {
			stalled = append(stalled, service)
		}
	}
	return stalled
}
