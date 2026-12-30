package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/scope"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/source"
	"proxy_dispatcher/internal/status"
)

// AddSource 添加一个来源，并让 services 里的服务可以自动选择它的节点。先确认能用才会保存。
func (dispatcher *Dispatcher) AddSource(ctx context.Context, added settings.AddedSource, services []string) error {
	if !dispatcher.isReady() {
		return status.ErrNotReady
	}
	if err := dispatcher.sourceStore.checkName(added.Name); err != nil {
		return err
	}
	added, prepared, err := dispatcher.examineSource(ctx, added)
	if err != nil {
		return err
	}
	return dispatcher.execute(ctx, func(ctx context.Context) error {
		// 检查内容可能用了几十秒，期间也许已经加了同名的
		if err := dispatcher.sourceStore.checkName(added.Name); err != nil {
			return err
		}
		saved := dispatcher.services.current().withoutSource(added.Name)
		for _, name := range services {
			if _, exists := dispatcher.services.find(name); !exists {
				return status.ErrUnknownService
			}
			saved = saved.withSource(name, added.Name)
		}
		next := sourcePlan{added: dispatcher.sourceStore.with(added), prepared: append(slices.Clone(dispatcher.sources), prepared), services: saved}
		if err := dispatcher.changeSources(ctx, next); err != nil {
			return err
		}
		dispatcher.logger.Info("added a source", "source", added.Name, "kind", added.Kind, "services", services)
		return dispatcher.configureServices(ctx, services)
	})
}

// ChangeSource 换掉来源的内容，比如机场换了订阅地址。服务对它的设置都保留。
func (dispatcher *Dispatcher) ChangeSource(ctx context.Context, name, value string) error {
	if !dispatcher.isReady() {
		return status.ErrNotReady
	}
	added, err := dispatcher.sourceStore.findAdded(name)
	if err != nil {
		return err
	}
	added.Value, added.BypassProcesses = value, nil
	added, prepared, err := dispatcher.examineSource(ctx, added)
	if err != nil {
		return err
	}
	return dispatcher.execute(ctx, func(ctx context.Context) error {
		if _, err := dispatcher.sourceStore.findAdded(name); err != nil {
			return err
		}
		sources := slices.Clone(dispatcher.sources)
		sources[slices.Index(sources, findSource(sources, name))] = prepared
		next := sourcePlan{added: dispatcher.sourceStore.with(added), prepared: sources, services: dispatcher.services.current()}
		if err := dispatcher.changeSources(ctx, next); err != nil {
			return err
		}
		dispatcher.logger.Info("changed a source", "source", name)
		return nil
	})
}

// DeleteSource 删除在页面上添加的来源。正在使用它的服务先换到别的出口。
func (dispatcher *Dispatcher) DeleteSource(ctx context.Context, name string) error {
	return dispatcher.execute(ctx, func(ctx context.Context) error {
		if _, err := dispatcher.sourceStore.findAdded(name); err != nil {
			return err
		}
		users := dispatcher.servicesUsing(name)
		saved := dispatcher.services.current().withoutSource(name)
		if err := dispatcher.leaveSource(ctx, users, saved); err != nil {
			return err
		}
		remaining := slices.DeleteFunc(slices.Clone(dispatcher.sources), func(prepared *preparedSource) bool { return prepared.Name() == name })
		next := sourcePlan{added: dispatcher.sourceStore.without(name), prepared: remaining, services: saved}
		if err := dispatcher.changeSources(ctx, next); err != nil {
			return errors.Join(err, dispatcher.configureServices(context.WithoutCancel(ctx), users))
		}
		dispatcher.logger.Info("deleted a source", "source", name)
		return source.Discard(dispatcher.settings.DataDir, name)
	})
}

// UpdateSource 马上重新读取一个订阅，不等每天的定时更新。
func (dispatcher *Dispatcher) UpdateSource(ctx context.Context, name string) error {
	var subscription *source.SubscriptionSource
	find := func(context.Context) error {
		prepared := findSource(dispatcher.sources, name)
		if prepared == nil {
			return settings.ProblemSourceUnknown
		}
		found, isSubscription := prepared.Source.(*source.SubscriptionSource)
		if !isSubscription {
			return settings.ProblemSourceKindInvalid
		}
		subscription = found
		return nil
	}
	if err := dispatcher.execute(ctx, find); err != nil {
		return err
	}
	previous := subscription
	content, fetchError := subscription.Fetch(ctx)
	return dispatcher.execute(ctx, func(ctx context.Context) error {
		if err := find(ctx); err != nil || subscription != previous {
			return err
		}
		defer dispatcher.monitor.Publish()
		if fetchError != nil {
			_ = subscription.Fail(fetchError)
			return fetchError
		}
		hasChanged, err := subscription.Apply(content)
		if err != nil {
			return err
		}
		dispatcher.logger.Info("updated a source", "source", name, "changed", hasChanged)
		if !hasChanged {
			return nil
		}
		if err := dispatcher.controller.ReloadProvider(ctx, name); err != nil {
			return fmt.Errorf("reload nodes of source %q: %w", name, err)
		}
		_, err = dispatcher.registerLoadedNodes(ctx)
		return err
	})
}

// examineSource 确认来源现在能用，订阅会下载一次。返回的内容补全了添加时才能知道的部分。
func (dispatcher *Dispatcher) examineSource(ctx context.Context, added settings.AddedSource) (settings.AddedSource, *preparedSource, error) {
	configured, err := added.Settings()
	if err != nil {
		return added, nil, err
	}
	if configured.Type == settings.SourceTypeLocalProxy {
		endpoint, err := settings.ParseEndpoint(configured.Endpoint)
		if err != nil {
			return added, nil, settings.ProblemEndpointInvalid
		}
		if endpoint.IsLoopback() && slices.Contains([]int{dispatcher.settings.ListenPort, dispatcher.settings.WebPort, dispatcher.pagePort}, endpoint.Port) {
			return added, nil, settings.ProblemEndpointLoop
		}
		if !source.IsReachable(ctx, endpoint.Address()) {
			return added, nil, settings.ProblemClientUnreachable
		}
	}
	created, err := source.New(configured, dispatcher.sourceOptions())
	if err != nil {
		return added, nil, err
	}
	prepared := &preparedSource{Source: created, configured: configured}
	if subscription, isSubscription := created.(*source.SubscriptionSource); isSubscription {
		content, err := subscription.Fetch(ctx)
		if err != nil {
			return added, nil, err
		}
		subscription.Hold(content)
		prepared.contribution = subscription.Contribution()
		return added, prepared, nil
	}
	if prepared.contribution, err = created.Prepare(ctx); err != nil {
		return added, nil, err
	}
	added.BypassProcesses = prepared.contribution.BypassProcesses
	return added, prepared, nil
}

func (dispatcher *Dispatcher) sourceOptions() source.Options {
	return source.Options{
		Logger: dispatcher.logger, DataDir: dispatcher.settings.DataDir, ReadOnly: dispatcher.readOnly,
		DirectIsBound: dispatcher.settings.InterfaceName != "", Entrance: localAddress(dispatcher.settings.ListenPort),
	}
}

// changeSources 换用另一组来源，已有的连接不受影响。失败时退回原来的。
func (dispatcher *Dispatcher) changeSources(ctx context.Context, next sourcePlan) error {
	previous := sourcePlan{added: dispatcher.sourceStore.current(), prepared: dispatcher.sources, services: dispatcher.services.current()}
	err := dispatcher.applySources(ctx, next)
	if err == nil {
		return nil
	}
	return errors.Join(err, dispatcher.applySources(context.WithoutCancel(ctx), previous))
}

func (dispatcher *Dispatcher) applySources(ctx context.Context, plan sourcePlan) error {
	replaced := dispatcher.sources
	dispatcher.useSources(plan.prepared)
	for _, prepared := range plan.prepared {
		subscription, isSubscription := prepared.Source.(*source.SubscriptionSource)
		if !isSubscription || slices.Contains(replaced, prepared) {
			continue
		}
		if err := subscription.Place(); err != nil {
			return err
		}
	}
	if err := errors.Join(dispatcher.sourceStore.save(plan.added), dispatcher.services.save(plan.services)); err != nil {
		return err
	}
	if err := dispatcher.useServices(); err != nil {
		return err
	}
	if err := dispatcher.reloadCore(ctx); err != nil {
		return err
	}
	for _, former := range replaced {
		if findSource(plan.prepared, former.Name()) == nil {
			if err := dispatcher.registry.ReplaceSource(former.Name(), nil); err != nil {
				return err
			}
		}
	}
	missing, err := dispatcher.registerLoadedNodes(ctx)
	if err != nil {
		return err
	}
	for _, name := range missing {
		// 原来就没有节点的来源不影响这次操作
		if !slices.Contains(replaced, findSource(plan.prepared, name)) {
			return settings.ProblemNoNodes
		}
	}
	dispatcher.monitor.ReorderSources(dispatcher.sourceOrder.order)
	if err := dispatcher.monitor.Reapply(ctx); err != nil {
		return err
	}
	dispatcher.monitor.Publish()
	return nil
}

// useSources 让下一次生成的 mihomo 配置包含这些来源。
func (dispatcher *Dispatcher) useSources(sources []*preparedSource) {
	dispatcher.sources = sources
	input := &dispatcher.coreInput
	input.Proxies, input.Providers, input.BypassProcesses = nil, make(map[string]map[string]any), nil
	var names []string
	for _, prepared := range sources {
		names = append(names, prepared.Name())
		input.Proxies = append(input.Proxies, prepared.contribution.Proxies...)
		input.BypassProcesses = mergeProcesses(input.BypassProcesses, prepared.contribution.BypassProcesses)
		if prepared.hasNodeList() {
			input.Providers[prepared.Name()] = prepared.contribution.Provider
		}
	}
	dispatcher.services.setSources(names)
	dispatcher.pageRules.setBypassedPrograms(input.BypassProcesses)
	if dispatcher.sourceOrder != nil {
		dispatcher.sourceOrder.setSources(names)
	}
}

// registerLoadedNodes 登记 mihomo 已经读到的全部节点，返回还没有节点的来源。
func (dispatcher *Dispatcher) registerLoadedNodes(ctx context.Context) ([]string, error) {
	nodes, err := dispatcher.controller.ProviderNodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("list nodes: %w", err)
	}
	var missing []string
	for _, prepared := range dispatcher.sources {
		name := prepared.Name()
		switch {
		case !prepared.hasNodeList():
			err = dispatcher.registerLocalProxy(name)
		case len(nodes[name]) == 0:
			// 更新失败时 mihomo 可能暂时返回空列表，保留原有登记
			missing = append(missing, name)
		default:
			err = dispatcher.registerNodes(name, nodes[name])
		}
		if err != nil {
			return missing, err
		}
	}
	return missing, nil
}

func (dispatcher *Dispatcher) registerLocalProxy(name string) error {
	local := []outlet.Outlet{{Name: name, Source: name, Kind: outlet.KindLocalProxy}}
	if slices.Equal(dispatcher.registry.Source(name), local) {
		return nil
	}
	return dispatcher.registry.ReplaceSource(name, local)
}

// servicesUsing 返回可以使用这个来源的服务，包括只能手动选定的。
func (dispatcher *Dispatcher) servicesUsing(sourceName string) []string {
	var users []string
	for _, service := range dispatcher.services.list() {
		plan, err := dispatcher.services.resolve(service)
		if err == nil && slices.ContainsFunc(dispatcher.registry.Source(sourceName), func(candidate outlet.Outlet) bool { return plan.Selection.UseOf(candidate) != scope.UseNever }) {
			users = append(users, service.Name)
		}
	}
	return users
}

func (dispatcher *Dispatcher) configureServices(ctx context.Context, names []string) error {
	return dispatcher.configureServicesAs(ctx, names, dispatcher.services.current())
}

func (dispatcher *Dispatcher) configureServicesAs(ctx context.Context, names []string, saved savedServices) error {
	for _, name := range names {
		service, exists := dispatcher.services.find(name)
		if !exists {
			continue
		}
		plan, err := dispatcher.services.apply(service, saved.Changes[name])
		if err != nil {
			return err
		}
		if err := dispatcher.monitor.Configure(ctx, name, plan); err != nil {
			return err
		}
	}
	return nil
}

// leaveSource 在删除来源之前，让使用它的服务换用新的设置。它们都必须还有别的出口可以自动选择。
func (dispatcher *Dispatcher) leaveSource(ctx context.Context, users []string, saved savedServices) error {
	for _, name := range users {
		service, _ := dispatcher.services.find(name)
		plan, err := dispatcher.services.apply(service, saved.Changes[name])
		if err != nil {
			return err
		}
		if !dispatcher.hasAutomaticOutlet(plan) {
			return settings.ProblemSourceNeeded
		}
	}
	return dispatcher.configureServicesAs(ctx, users, saved)
}

func (dispatcher *Dispatcher) hasAutomaticOutlet(plan scope.Plan) bool {
	isAutomatic := func(candidate outlet.Candidate) bool { return !candidate.IsManualOnly }
	return slices.ContainsFunc(dispatcher.registry.Candidates(plan.Selection.Automatic, plan.Selection.Manual), isAutomatic)
}

// describeSources 返回来源现在的状态，不包含订阅地址。只能在主循环里调用。
func (dispatcher *Dispatcher) describeSources() []status.Source {
	var described []status.Source
	for _, name := range dispatcher.sourceOrder.displayed() {
		prepared := findSource(dispatcher.sources, name)
		if prepared == nil {
			continue
		}
		item := status.Source{Name: name, Kind: string(prepared.configured.Kind()), IsAdded: !dispatcher.sourceStore.isConfigured(name)}
		if subscription, isSubscription := prepared.Source.(*source.SubscriptionSource); isSubscription {
			details := subscription.Details()
			item.UpdatedAt = details.UpdatedAt
			if details.Usage != nil {
				item.Usage = &status.SourceUsage{UsedBytes: details.Usage.UsedBytes, TotalBytes: details.Usage.TotalBytes, ExpiresAt: details.Usage.ExpiresAt}
			}
			if problem, isProblem := errors.AsType[settings.Problem](details.Failure); isProblem {
				item.Failure = string(problem)
			}
		}
		described = append(described, item)
	}
	return described
}
