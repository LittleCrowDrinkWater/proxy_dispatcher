package app

import (
	"fmt"
	"time"

	"proxy_dispatcher/internal/status"
)

// alertPatience 是没有出口多久之后才提醒，多数情况下程序自己很快就能换到可用的出口。
const alertPatience = 30 * time.Second

// alert 是一件需要用户处理的事，程序自己恢复不了，或者已经试过一段时间。
type alert struct {
	// subject 用来认出同一件事
	subject string
	text    string
	// patience 是持续多久之后才提醒
	patience time.Duration
}

func collectAlerts(snapshot status.Snapshot) []alert {
	var alerts []alert
	if conflict := snapshot.ListenPortConflict; conflict != nil {
		text := fmt.Sprintf("代理端口 %d 用不了，代理还没有启动。", conflict.Port)
		if conflict.Program != "" {
			text = fmt.Sprintf("代理端口 %d 正被 %s 占用，代理还没有启动。", conflict.Port, conflict.Program)
		}
		alerts = append(alerts, alert{subject: "listen_port", text: text, patience: alertPatience})
	}
	if snapshot.Tun.State == status.TunFailed {
		alerts = append(alerts, alert{subject: "tun", text: "TUN 没有打开成功，不看系统代理的程序暂时不经过代理。"})
	}
	// 断网时换哪个出口都没有用，用户自己也看得出来。还没有添加来源时没有出口是正常的，页面上会说明要做什么
	if snapshot.Phase != status.PhaseRunning || snapshot.IsOffline || len(snapshot.Sources) == 0 {
		return alerts
	}
	for _, service := range snapshot.Services {
		if service.Current == "" {
			alerts = append(alerts, alert{subject: "service " + service.Name, text: service.Name + " 没有可用的出口，请求正在被拒绝。", patience: alertPatience})
		}
	}
	return alerts
}
