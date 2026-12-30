export const kinds = {
  site: { title: "网站", placeholder: "example.com，或者粘贴网址", hint: "包括它的子域名。几条规则都符合时，范围更小的优先。" },
  program: { title: "程序", placeholder: "chrome.exe，或者粘贴完整路径", hint: "已经单独指定过的网站仍按网站的规则走，例如 Claude。选「屏蔽」时例外，这个程序的外网访问全部拦下。" },
  network: { title: "IP 段", placeholder: "203.0.113.0/24，或者单个 IP", hint: "已经单独指定过的网站仍按网站的规则走。局域网地址固定直连，不能设置。" },
};

export const ruleProblems = {
  site_invalid: "网址不对，请输入 example.com 这样的域名，不支持中文域名。",
  site_is_address: "这是 IP 地址，请把类型改成「IP 段」。",
  program_invalid: "程序名不对，请输入 chrome.exe 这样的文件名。",
  program_bypassed: "这是代理客户端自己的程序，必须直连，否则会形成回环。",
  network_invalid: "IP 段不对，请输入 203.0.113.0/24 或 203.0.113.9 这样的地址。",
  network_too_broad: "范围太大，几乎等于全部流量。",
  network_local: "局域网和本机地址固定直连，不用设置。",
  target_unknown: "选的服务已经不存在了。",
  region_unchecked: "Claude 不能设为直连，也不能走可能直连的服务：在不支持的地区会暴露位置。需要直连时，请在出口页为 Claude 所在的服务选直连，那里会先检查地区。",
  too_many: "最多添加 500 条，请先删除一些。",
};

const fixedTargets = [["direct", "直连"], ["block", "屏蔽"]];
const servicePrefix = "service:";

export function targetOptions(services) {
  return [...(services ?? []).map(({ name }) => [servicePrefix + name, name]), ...fixedTargets];
}

export function encodeTarget({ action, service }) {
  return action === "service" ? servicePrefix + service : action;
}

export function decodeTarget(target) {
  return target.startsWith(servicePrefix) ? { action: "service", service: target.slice(servicePrefix.length) } : { action: target, service: "" };
}

export function sortRules(rules) {
  const order = Object.keys(kinds);
  return [...rules].sort((left, right) => order.indexOf(left.kind) - order.indexOf(right.kind) || left.value.localeCompare(right.value));
}

export function rulesOf(service, rules) {
  return sortRules((rules ?? []).filter((rule) => rule.action === "service" && rule.service === service));
}

const trafficLimit = 5;

// 一个服务适用于哪些流量，包括配置文件里的网站和用户自己加的规则。没有生效的规则不算
export function describeTraffic(service, rules) {
  const values = [...(service.domains ?? []), ...rulesOf(service.name, rules).filter(({ problem }) => !problem).map(({ value }) => value)];
  const listed = values.slice(0, trafficLimit).join("、") + (values.length > trafficLimit ? ` 等 ${values.length} 项` : "");
  return [listed, service.is_default ? "其他所有国外网站" : ""].filter(Boolean).join("，以及") || "还没有指定，点「编辑」添加网站或程序";
}

const isAddress = (host) => host.includes(":") || /^\d+(\.\d+){3}$/.test(host);

// com.cn、co.uk 这类后缀下面的一级才是网站自己的域名
const isSharedSuffix = (labels) => labels.at(-1).length === 2 && ["ac", "co", "com", "edu", "gov", "net", "org"].includes(labels.at(-2));

// 从一条连接推测用户可能想设置的规则，最常用的排在前面
export function suggestRules({ host, process }) {
  const suggestions = [];
  if (isAddress(host)) {
    suggestions.push({ kind: "network", value: host });
  } else if (host.includes(".")) {
    const labels = host.toLowerCase().split(".");
    const base = labels.slice(isSharedSuffix(labels) ? -3 : -2).join(".");
    suggestions.push({ kind: "site", value: base });
    if (base !== host.toLowerCase()) suggestions.push({ kind: "site", value: host.toLowerCase() });
  }
  if (process) suggestions.push({ kind: "program", value: process });
  return suggestions;
}

// 代理客户端自己的流量和局域网排在所有规则之前，设置了也不起作用
export function canSetRule({ rule_kind: kind, rule_value: value }) {
  return kind !== "ProcessName" && !(kind === "GeoIP" && value?.toLowerCase() === "lan");
}

export function describeSuggestion({ kind, value }) {
  return kind === "site" ? `${value} 和它的子域名` : kind === "program" ? `${value} 的流量` : `访问 ${value} 的流量`;
}
