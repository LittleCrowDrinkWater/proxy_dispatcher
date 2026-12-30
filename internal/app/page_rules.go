package app

import (
	"context"

	"proxy_dispatcher/internal/routing"
	"proxy_dispatcher/internal/status"
)

func (dispatcher *Dispatcher) PageRules() ([]routing.CheckedRule, error) {
	if !dispatcher.isReady() {
		return nil, status.ErrNotReady
	}
	return dispatcher.pageRules.checked(), nil
}

// SavePageRule 添加一条规则，或者改变已有规则的去向。
func (dispatcher *Dispatcher) SavePageRule(ctx context.Context, rule routing.Rule) error {
	if !dispatcher.isReady() {
		return status.ErrNotReady
	}
	checked, err := dispatcher.pageRules.check(rule)
	if err != nil {
		return err
	}
	return dispatcher.changePageRules(ctx, func(rules []routing.Rule) ([]routing.Rule, error) { return routing.Put(rules, checked) })
}

func (dispatcher *Dispatcher) DeletePageRule(ctx context.Context, kind routing.Kind, value string) error {
	return dispatcher.changePageRules(ctx, func(rules []routing.Rule) ([]routing.Rule, error) { return routing.Remove(rules, kind, value), nil })
}

func (dispatcher *Dispatcher) DeletePageRules(ctx context.Context) error {
	return dispatcher.changePageRules(ctx, func([]routing.Rule) ([]routing.Rule, error) { return nil, nil })
}

// changePageRules 先保存再应用，否则重启后会变回原来的规则。
func (dispatcher *Dispatcher) changePageRules(ctx context.Context, change func(rules []routing.Rule) ([]routing.Rule, error)) error {
	return dispatcher.execute(ctx, func(ctx context.Context) error {
		rules, err := change(dispatcher.pageRules.list())
		if err != nil {
			return err
		}
		if err := dispatcher.pageRules.save(rules); err != nil {
			return err
		}
		dispatcher.logger.Info("changed page rules", "count", len(rules))
		return dispatcher.pageRules.apply(ctx, dispatcher.controller)
	})
}
