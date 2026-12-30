package probe

import "slices"

// Judge 根据直连对照判定一个代理出口的状态，sites 是全部检测网站。
func Judge(observation Observation, control Control, sites []string) Verdict {
	verdict := judgeRoute(observation, control, sites)
	if verdict == VerdictHealthy && observation.IsUnstable {
		return VerdictUnstable
	}
	return verdict
}

func judgeRoute(observation Observation, control Control, sites []string) Verdict {
	if !observation.IsReachable() {
		return VerdictUnreachable
	}
	if len(observation.Opened) == 0 {
		return VerdictDegraded
	}
	if !control.IsUsable() {
		// 没有可靠的对照，只有全部打开才算正常：悄悄变成直连的出口在受限网络里做不到
		if slices.ContainsFunc(sites, func(site string) bool { return !observation.HasOpened(site) }) {
			return VerdictDegraded
		}
		return VerdictHealthy
	}
	if slices.ContainsFunc(observation.Opened, control.Proves) {
		return VerdictHealthy
	}
	if observation.ExitAddress != "" && observation.ExitAddress != control.ExitAddress {
		return VerdictHealthy
	}
	return VerdictNotProxied
}
