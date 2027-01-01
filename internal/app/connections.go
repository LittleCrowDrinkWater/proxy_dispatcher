package app

import (
	"context"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/status"
)

// isReady 为真之后才能使用 controller，它在启动过程中由另一个协程创建。
func (dispatcher *Dispatcher) isReady() bool {
	return dispatcher.published.Load() != nil
}

// Connections 返回用户的连接，不包含检测和查询域名产生的。
func (dispatcher *Dispatcher) Connections(ctx context.Context) ([]status.Connection, error) {
	connections, err := dispatcher.userConnections(ctx)
	described := make([]status.Connection, 0, len(connections))
	for _, connection := range connections {
		described = append(described, status.Connection{
			ID:        connection.ID,
			Host:      connection.Metadata.Target(),
			Port:      connection.Metadata.DestinationPort,
			Network:   connection.Metadata.Network,
			Process:   connection.Metadata.Process,
			Route:     dispatcher.describeRoute(connection),
			StartedAt: connection.Start,
			Upload:    connection.Upload,
			Download:  connection.Download,
		})
	}
	return described, err
}

func (dispatcher *Dispatcher) CloseConnection(ctx context.Context, id string) error {
	if !dispatcher.isReady() {
		return status.ErrNotReady
	}
	return dispatcher.controller.CloseConnection(ctx, id)
}

// CloseConnections 逐条关闭用户的连接。mihomo 一次关闭全部的接口会连同检测一起中断，造成误判。
func (dispatcher *Dispatcher) CloseConnections(ctx context.Context) error {
	connections, err := dispatcher.userConnections(ctx)
	for _, connection := range connections {
		if err == nil {
			err = dispatcher.controller.CloseConnection(ctx, connection.ID)
		}
	}
	return err
}

func (dispatcher *Dispatcher) Rules(ctx context.Context) ([]status.Rule, error) {
	if !dispatcher.isReady() {
		return nil, status.ErrNotReady
	}
	rules, err := dispatcher.controller.Rules(ctx)
	active := dispatcher.pageRules.active()
	described := make([]status.Rule, 0, len(rules))
	for _, rule := range rules {
		converted := status.Rule{Kind: rule.Type, Value: rule.Payload, Service: rule.Service(), IsBlocked: rule.IsBlocked(), HitCount: rule.Usage.HitCount}
		if set, isPageRule := dispatcher.pageRules.find(rule.Payload); isPageRule && rule.IsRuleSet() {
			converted.Kind, converted.Value, converted.Count = status.PageRules, string(set.Kind), len(set.Lines(active))
			if converted.Count == 0 {
				continue
			}
		}
		if mihomo.IsKnownForeignRule(rule.Type) {
			converted.Kind, converted.Value = status.KnownForeignSites, ""
		}
		if rule.Usage.HitCount > 0 {
			converted.LastHitAt = rule.Usage.HitAt
		}
		described = append(described, converted)
	}
	return described, err
}

func (dispatcher *Dispatcher) userConnections(ctx context.Context) ([]mihomo.Connection, error) {
	if !dispatcher.isReady() {
		return nil, status.ErrNotReady
	}
	connections, err := dispatcher.controller.Connections(ctx)
	users := make([]mihomo.Connection, 0, len(connections))
	for _, connection := range connections {
		if !connection.IsProbe() && !connection.IsInternal() {
			users = append(users, connection)
		}
	}
	return users, err
}

func (dispatcher *Dispatcher) describeRoute(connection mihomo.Connection) status.Route {
	service, outletName := connection.Route()
	route := status.Route{Service: service, Outlet: outletName, RuleKind: connection.Rule, RuleValue: connection.RulePayload}
	if set, isPageRule := dispatcher.pageRules.find(connection.RulePayload); isPageRule {
		route.RuleKind, route.RuleValue = status.PageRules, string(set.Kind)
	}
	if mihomo.IsKnownForeignRule(connection.Rule) {
		route.RuleKind, route.RuleValue = status.KnownForeignSites, ""
	}
	return route
}
