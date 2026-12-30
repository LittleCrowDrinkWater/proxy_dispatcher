package probe

import "slices"

const controlHistorySize = 5

// ControlHistory 合并最近几次直连检测的结果。
//
// 直连偶尔一次打不开某个网站，不代表它平时打不开；只看最近一次会把没有走代理的出口误判为正常。
type ControlHistory struct {
	observations []Observation
	trusted      bool
}

func (history *ControlHistory) Add(observation Observation, trusted bool) {
	if history.isDifferentNetwork(observation, trusted) {
		history.observations = nil
	}
	history.trusted = trusted
	history.observations = append(history.observations, observation)
	if len(history.observations) > controlHistorySize {
		history.observations = history.observations[1:]
	}
}

func (history *ControlHistory) isDifferentNetwork(observation Observation, trusted bool) bool {
	if len(history.observations) == 0 {
		return false
	}
	previous := history.observations[len(history.observations)-1].ExitAddress
	return trusted != history.trusted || (previous != "" && observation.ExitAddress != "" && previous != observation.ExitAddress)
}

func (history *ControlHistory) Current() Control {
	control := Control{Trusted: history.trusted}
	for _, observation := range history.observations {
		for _, site := range observation.Opened {
			if !slices.Contains(control.Opened, site) {
				control.Opened = append(control.Opened, site)
			}
		}
		if observation.ExitAddress != "" {
			control.ExitAddress = observation.ExitAddress
		}
		control.Complete = true
	}
	return control
}
