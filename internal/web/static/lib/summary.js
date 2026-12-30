import { elapsed } from "./format.js";
import { indexOutlets } from "./outlets.js";

export function describeOverall(snapshot, isConnected, isRestarting = false) {
  if (isRestarting) return { tone: "idle", text: "正在重新启动" };
  if (!isConnected) return { tone: "critical", text: "程序没有运行" };
  if (snapshot?.listen_port_conflict) return { tone: "critical", text: "代理端口被占用" };
  if (!snapshot || snapshot.phase === "starting") return { tone: "idle", text: "正在启动" };
  if (snapshot.phase === "checking") return { tone: "idle", text: "正在首次检测" };
  if (snapshot.is_offline) return { tone: "critical", text: "网络断开" };
  if (needsSource(snapshot)) return { tone: "warning", text: "还没有来源" };
  if (rejectedServices(snapshot).length > 0) return { tone: "critical", text: "有服务没有可用出口" };
  const outlets = indexOutlets(snapshot);
  const verdicts = (snapshot.services ?? []).map((service) => outlets.get(service.current)?.verdict);
  if (verdicts.some((verdict) => !verdict)) return { tone: "idle", text: "正在检测选定的出口" };
  return verdicts.every((verdict) => verdict === "healthy") ? { tone: "good", text: "运行正常" } : { tone: "warning", text: "有出口需要留意" };
}

export function describeSchedule(snapshot, isConnected) {
  if (!snapshot?.updated_at) return "";
  const updated = `${elapsed(snapshot.updated_at)}前更新`;
  if (!isConnected || !snapshot.next_check_at) return updated;
  const remaining = Math.round((new Date(snapshot.next_check_at) - Date.now()) / 1000);
  return remaining > 0 ? `${updated}，${remaining} 秒后再检测` : `${updated}，正在检测`;
}

export function describeSystemProxy({ state, server }) {
  switch (state) {
    case "on":
      return { tone: "good", text: "浏览器等跟随系统代理的程序都经过这里", note: "退出程序时自动恢复原来的设置。命令行程序大多不看系统代理，可以打开 TUN，或者单独设置。" };
    case "replaced":
      return {
        tone: "warning",
        text: server ? `系统代理被改成了 ${server}，流量不再经过这里` : "系统代理在别处被关闭，流量不再经过这里",
        note: "没有自动改回来。需要的话重新打开，不需要就保持现状。",
      };
    default:
      return {
        tone: "idle",
        text: server ? `系统代理正指向其他程序（${server}）` : "跟随系统代理的程序现在不经过这里",
        note: "打开后，浏览器等程序会自动经过这里，不用逐个设置。退出程序时恢复原来的设置。",
      };
  }
}

export function describeTun({ state, other_adapter: other, problem }, isAsking) {
  if (isAsking) return { tone: "idle", text: "正在切换", note: "第一次打开时 Windows 会请你授权。没有看到提示的话，留意任务栏上闪烁的图标。" };
  const conflict = other && `「${other}」正开着，要先在它自己的程序里关掉。`;
  switch (state) {
    case "on":
      return other
        ? { tone: "warning", text: `「${other}」也开着，两个虚拟网卡会互相争抢`, note: "请在它自己的程序里关掉，或者关闭这里的 TUN。" }
        : { tone: "good", text: "全机流量都经过这里", note: "命令行程序不用再设置代理。退出程序时自动撤销。" };
    case "starting":
      return { tone: "idle", text: "正在打开", note: "通常需要几秒，期间网络会短暂中断。" };
    case "waiting":
      return { tone: "warning", text: "条件合适时自动打开", note: conflict || "还没有连上网络，或者正在确认网络已经稳定，通常需要一两分钟。" };
    case "failed":
      return { tone: "critical", text: "没有打开成功，暂时按普通方式运行", note: `原因：${problem}` };
    default:
      return { tone: "idle", text: "不看系统代理的程序现在不经过这里", note: conflict || "打开后，命令行程序和游戏等都会经过这里，不用逐个设置。切换时现有的连接会断开。" };
  }
}

export function collectNotices(snapshot, isConnected, isRestarting = false) {
  if (isRestarting) return [["idle", "正在用新的设置重新启动，网络会中断几秒。"]];
  if (!isConnected) return [["critical", snapshot ? "连接不上调度程序，下面是断开之前的状态。" : "连接不上调度程序，请确认它正在运行。"]];
  if (!snapshot) return [];
  const notices = [];
  const { listen_port_conflict: entrance, page_conflict: page } = snapshot;
  if (entrance) {
    notices.push(["critical", entrance.program
      ? `代理端口 ${entrance.port} 正被 ${entrance.program} 占用，代理还没有启动。关掉那个程序后会自动继续，也可以在「设置」里换一个端口。`
      : `代理端口 ${entrance.port} 用不了，可能被 Windows 保留了，代理还没有启动。请在「设置」里换一个端口。`]);
  }
  if (page) {
    notices.push(["warning", `页面端口 ${page.port} ${page.program ? `正被 ${page.program} 占用` : "用不了"}，这次临时换了一个，下次启动时地址还会变。建议在「设置」里换一个固定的端口。`]);
  }
  if (snapshot.is_offline) notices.push(["critical", "直连和已检测的出口都连不上，按断网处理：保持现有出口，恢复后继续检测。"]);
  if (needsSource(snapshot)) {
    notices.push(["warning", "还没有来源，经过代理的请求会被拒绝。先在概览页添加一个，再打开系统代理或 TUN。"]);
  } else {
    for (const service of rejectedServices(snapshot)) {
      notices.push(["critical", `${service.name} 没有可用的出口，请求正在被拒绝，没有改为直连。找到可用的出口后会自动恢复。`]);
    }
  }
  const active = snapshot.active_tun_sources ?? [];
  if (active.length > 0) {
    notices.push(["warning", `${active.join("、")} 的虚拟网卡（TUN）开着，直连流量也会经过它。检测仍然进行，但会更慢，流量也更多。`]);
  }
  return notices;
}

// 第一次使用时没有来源是正常的，要说的是下一步做什么，而不是哪里坏了
export function needsSource(snapshot) {
  return (snapshot.sources ?? []).length === 0 && rejectedServices(snapshot).length > 0;
}

function rejectedServices(snapshot) {
  return snapshot.phase === "running" ? (snapshot.services ?? []).filter((service) => !service.current) : [];
}
