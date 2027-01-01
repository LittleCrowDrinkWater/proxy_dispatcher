package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/routing"
	"proxy_dispatcher/internal/scope"
	"proxy_dispatcher/internal/status"
)

func (dispatcher *Dispatcher) ServiceSettings() ([]status.ServiceSettings, error) {
	if !dispatcher.isReady() {
		return nil, status.ErrNotReady
	}
	var described []status.ServiceSettings
	sources := dispatcher.services.sourceNames()
	for _, service := range dispatcher.services.list() {
		plan, err := dispatcher.services.resolve(service)
		if err != nil {
			return nil, err
		}
		change := dispatcher.services.current().Changes[service.Name]
		item := status.ServiceSettings{
			Name:           service.Name,
			Policy:         string(plan.Policy),
			Sensitivity:    string(plan.Sensitivity),
			Scope:          scope.Describe(dispatcher.registry.All(), sources, plan.Selection),
			IsPolicyCustom: change.Policy != "",
			IsScopeCustom:  change.Scope != nil,
			IsAdded:        !dispatcher.services.isConfigured(service.Name),
		}
		if problem := deletionProblem(service); problem != nil {
			item.DeletionProblem = problem.Error()
		}
		if change.Scope != nil {
			// 用户设置过的原样返回，包括现在没有节点的地区
			for source, saved := range change.Scope.Sources {
				if slices.Contains(sources, source) {
					item.Scope.Sources[source] = saved
				}
			}
		}
		if isRegionLimited(service) {
			item.UnsupportedRegions = probe.UnsupportedCountries()
		}
		described = append(described, item)
	}
	return described, nil
}

// ChangeService 改变服务的切换策略和可以使用的出口，内容为空时恢复配置文件里的。
func (dispatcher *Dispatcher) ChangeService(ctx context.Context, name string, change scope.Change) error {
	if !change.IsValid() {
		return scope.ProblemInvalid
	}
	return dispatcher.execute(ctx, func(ctx context.Context) error {
		service, exists := dispatcher.services.find(name)
		if !exists {
			return status.ErrUnknownService
		}
		plan, err := dispatcher.services.apply(service, change)
		if err != nil {
			return err
		}
		if !dispatcher.hasAutomaticOutlet(plan) {
			return scope.ProblemNothingAutomatic
		}
		if err := dispatcher.services.save(dispatcher.services.current().withChange(name, change)); err != nil {
			return err
		}
		configure := func() error { return dispatcher.monitor.Configure(ctx, name, plan) }
		follow := func() error { return dispatcher.updateRuleTargets(ctx) }
		// 页面上指到这里的 Claude 规则会随着能不能使用直连而停用或生效，任何时候都不能让 Claude 走没有检查过地区的直连
		if plan.Selection.CanUseDirect() {
			configure, follow = follow, configure
		}
		if err := configure(); err != nil {
			return err
		}
		return follow()
	})
}

// updateRuleTargets 按服务现在的设置重新判断哪些页面规则有效。
func (dispatcher *Dispatcher) updateRuleTargets(ctx context.Context) error {
	services, err := dispatcher.services.routingServices()
	if err != nil {
		return err
	}
	dispatcher.pageRules.setServices(services)
	return dispatcher.pageRules.apply(ctx, dispatcher.controller)
}

// AddService 添加一个服务，由页面上的规则决定哪些流量使用它。名称和删除过的服务相同时，恢复配置文件里的那个。
func (dispatcher *Dispatcher) AddService(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	return dispatcher.execute(ctx, func(ctx context.Context) error {
		if err := dispatcher.services.checkName(name); err != nil {
			return err
		}
		var updated savedServices
		removed := dispatcher.services.removed()
		if index := slices.IndexFunc(removed, func(service string) bool { return strings.EqualFold(service, name) }); index >= 0 {
			name = removed[index]
			updated = dispatcher.services.current().withRestored(name)
		} else {
			updated = dispatcher.services.withAdded(name)
		}
		if err := dispatcher.replaceServices(ctx, updated, dispatcher.pageRules.list()); err != nil {
			return errors.Join(err, dispatcher.monitor.Reapply(context.WithoutCancel(ctx)))
		}
		if err := dispatcher.monitor.Reapply(ctx); err != nil {
			return err
		}
		added, _ := dispatcher.services.find(name)
		plan, err := dispatcher.services.resolve(added)
		if err != nil {
			return err
		}
		dispatcher.logger.Info("added a service", "service", name)
		return dispatcher.monitor.AddService(ctx, added, plan)
	})
}

// RenameService 给在页面上添加的服务改名，它的设置、出口和指向它的规则都保留。
func (dispatcher *Dispatcher) RenameService(ctx context.Context, name, renamed string) error {
	renamed = strings.TrimSpace(renamed)
	return dispatcher.execute(ctx, func(ctx context.Context) error {
		if err := dispatcher.services.checkRename(name, renamed); err != nil || name == renamed {
			return err
		}
		if err := dispatcher.monitor.Suspend(ctx, name); err != nil {
			return err
		}
		services := dispatcher.services.current().withRenamed(name, renamed)
		if err := dispatcher.replaceServices(ctx, services, routing.Retarget(dispatcher.pageRules.list(), name, renamed)); err != nil {
			return errors.Join(err, dispatcher.monitor.Reapply(context.WithoutCancel(ctx)))
		}
		dispatcher.logger.Info("renamed a service", "service", name, "renamed", renamed)
		return dispatcher.monitor.RenameService(ctx, name, renamed)
	})
}

// DeleteService 删除一个服务。指向它的规则保留但不再生效，那些流量按其他规则处理。
func (dispatcher *Dispatcher) DeleteService(ctx context.Context, name string) error {
	return dispatcher.execute(ctx, func(ctx context.Context) error {
		if err := dispatcher.services.checkDeletion(name); err != nil {
			return err
		}
		if err := dispatcher.monitor.Suspend(ctx, name); err != nil {
			return err
		}
		if err := dispatcher.replaceServices(ctx, dispatcher.services.without(name), dispatcher.pageRules.list()); err != nil {
			return errors.Join(err, dispatcher.monitor.Reapply(context.WithoutCancel(ctx)))
		}
		dispatcher.logger.Info("deleted a service", "service", name)
		return errors.Join(dispatcher.monitor.RemoveService(ctx, name), dispatcher.monitor.Reapply(ctx))
	})
}

// replaceServices 增减服务要改变策略组，只能让 mihomo 重新加载整个配置。已有的连接和虚拟网卡不受影响。
func (dispatcher *Dispatcher) replaceServices(ctx context.Context, updated savedServices, rules []routing.Rule) error {
	previous, previousRules := dispatcher.services.current(), dispatcher.pageRules.list()
	err := errors.Join(dispatcher.pageRules.save(rules), dispatcher.services.save(updated))
	if err == nil {
		err = dispatcher.useServices()
	}
	if err == nil {
		err = dispatcher.reloadCore(ctx)
	}
	if err == nil {
		return nil
	}
	// mihomo 拒绝新的配置时继续使用原来的，这里也要改回去，否则它重新启动时会读到有问题的配置
	return errors.Join(err, dispatcher.pageRules.save(previousRules), dispatcher.services.save(previous), dispatcher.useServices(), dispatcher.writeConfig())
}

// useServices 让下一次生成的 mihomo 配置包含现在的全部服务。
func (dispatcher *Dispatcher) useServices() error {
	services, err := dispatcher.services.routingServices()
	if err != nil {
		return err
	}
	dispatcher.pageRules.setServices(services)
	dispatcher.coreInput.RuleSets = dispatcher.pageRules.ruleSets()
	dispatcher.coreInput.Services = nil
	for _, service := range dispatcher.services.list() {
		dispatcher.coreInput.Services = append(dispatcher.coreInput.Services, mihomo.ServiceGroup{Name: service.Name, Domains: service.Domains(), IsDefault: service.IsDefault()})
	}
	return nil
}
