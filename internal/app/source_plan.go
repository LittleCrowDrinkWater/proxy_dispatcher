package app

import "proxy_dispatcher/internal/settings"

// sourcePlan 是一组来源和服务对它们的用法，增减来源时整体换用，失败时整体退回。
type sourcePlan struct {
	added    []settings.AddedSource
	prepared []*preparedSource
	services savedServices
}
