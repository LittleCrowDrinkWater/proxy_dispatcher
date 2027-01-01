import { kinds } from "./page_rules.js";

export const verdicts = {
  healthy: { tone: "good", text: "正常" },
  unstable: { tone: "warning", text: "时好时坏" },
  degraded: { tone: "warning", text: "部分网站打不开" },
  not_proxied: { tone: "serious", text: "没有走代理" },
  unreachable: { tone: "critical", text: "连不上" },
};

export const policies = {
  prefer_order: "按来源顺序优先",
  lowest_latency: "延迟最低优先",
  sticky: "不失效就不换",
};

export const policyNotes = {
  prefer_order: "先用排在前面的来源；它失效后换走，恢复一段时间再换回来",
  lowest_latency: "不分来源，有明显更快的就换",
  sticky: "适合 Claude 这类不想经常换地址的网站",
};

export const sensitivities = { sensitive: "灵敏", standard: "标准", stable: "稳定" };

export const sensitivityNotes = {
  sensitive: "出一次故障就换。换得最多，适合网页和视频。",
  standard: "连续失败 2 次，或者 10 分钟内出 2 次故障才换。",
  stable: "连续失败 3 次，或者 10 分钟内出 4 次故障才换。换得最少，但节点失效后要多等几秒。",
};

const reasons = {
  no_outlet_selected: "之前没有选定出口",
  current_outlet_failed: "原出口失效",
  current_outlet_unstable: "原出口时好时坏",
  current_outlet_misses_sites: "原出口打不开部分网站",
  direct_region_unsupported: "直连当前用不了 Claude",
  source_order_changed: "来源的优先顺序变了",
  preferred_outlet_recovered: "优先的出口恢复了",
  faster_outlet_found: "找到了更快的出口",
  current_outlet_is_manual_only: "原出口只能手动选择",
  current_outlet_excluded: "原出口已经不在这个服务的设置里",
};

const faults = ["current_outlet_failed", "current_outlet_unstable", "current_outlet_misses_sites"];

const outletNames = { direct: "直连", REJECT: "拒绝" };

export function outletTitle(name) {
  return outletNames[name] ?? name;
}

export function sourceTitle(source) {
  return source === "direct" ? "内置" : source;
}

export function describeOutlet(outlet) {
  if (outlet.verdict === "healthy" && outlet.recent_incidents > 0) {
    return { ...verdicts.healthy, text: `正常，近期故障 ${outlet.recent_incidents} 次` };
  }
  if (outlet.verdict) return verdicts[outlet.verdict] ?? { tone: "idle", text: outlet.verdict };
  if (outlet.is_unresponsive) return { tone: "critical", text: "测延迟无响应" };
  if (outlet.delay_milliseconds > 0) return { tone: "idle", text: "有响应，未完整检测" };
  return { tone: "idle", text: "还没检测" };
}

export function describeEvent(event) {
  const target = outletTitle(event.to);
  const origin = outletTitle(event.from);
  switch (event.kind) {
    case "switched":
      return {
        tone: faults.includes(event.reason) ? "warning" : "good",
        text: `${event.service}：${origin ? `从「${origin}」换到「${target}」` : `选用「${target}」`}`,
        note: event.ended_pin && event.reason !== "current_outlet_excluded" ? "手动固定的出口失效，已恢复自动" : origin ? reasons[event.reason] ?? event.reason : "",
      };
    case "restored":
      return { tone: "good", text: `${event.service}：沿用上次的「${target}」`, note: "" };
    case "pinned":
      return { tone: "good", text: `${event.service}：手动固定为「${target}」`, note: origin && origin !== target ? `之前是「${origin}」` : "" };
    case "released":
      return { tone: "good", text: `${event.service}：恢复自动，${origin === target ? "继续使用" : "换回"}「${target}」`, note: "" };
    case "rejected":
      return { tone: "critical", text: `${event.service}：没有可用的出口，开始拒绝请求`, note: origin ? `最后使用「${origin}」` : "" };
    case "disappeared":
      return { tone: "warning", text: `${event.service}：「${origin}」已经不在节点列表里`, note: "" };
    case "offline":
      return { tone: "critical", text: "网络断开，保持现有出口不变", note: "" };
    case "online":
      return { tone: "good", text: "网络恢复", note: "" };
    default:
      return { tone: "idle", text: event.kind, note: "" };
  }
}

export function describeRule(kind, value, count = 0) {
  const country = value?.toLowerCase();
  switch (kind) {
    case "ProcessName":
      return { text: `${value} 发出的流量`, note: "代理客户端自己的流量，送回代理会形成回环" };
    case "GeoIP":
      if (country === "lan") return { text: "局域网和本机地址", note: "" };
      return { text: country === "cn" ? "中国大陆的 IP" : `${value} 的 IP`, note: "" };
    case "IPCIDR":
      return { text: `${value} 内的地址`, note: "包括解析到这些地址的域名" };
    case "DomainSuffix":
      return { text: `${value} 和它的子域名`, note: "" };
    case "PageRules":
      return { text: `我添加的规则：${kinds[value]?.title ?? value}`, note: count > 0 ? `共 ${count} 条` : "" };
    case "KnownForeignSites":
      return { text: "常见的国外网站", note: "按名单识别，不用查询域名" };
    case "Match":
      return { text: "其他所有流量", note: "前面的规则都没有命中" };
    default:
      return { text: [kind, value].filter(Boolean).join(" ") || "未知规则", note: "" };
  }
}
