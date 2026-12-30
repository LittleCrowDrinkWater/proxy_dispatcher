import { elapsed } from "./format.js";
import { outletTitle } from "./labels.js";

export function indexOutlets(snapshot) {
  return new Map((snapshot?.outlets ?? []).map((outlet) => [outlet.name, outlet]));
}

// 出口可能刚从列表里消失，这时用它的完整名称
export function displayName(outlet, fallback) {
  return outletTitle(outlet?.label ?? fallback);
}

export function isResponsive(outlet) {
  return outlet.verdict === "healthy" || (outlet.delay_milliseconds > 0 && outlet.verdict !== "unreachable");
}

export function describeSpeed(speed) {
  if (!speed) return "网速没有测过";
  const megabits = speed.bits_per_second / 1e6;
  return `网速 ${megabits.toFixed(megabits < 10 ? 1 : 0)} Mbps · ${elapsed(speed.measured_at)}前`;
}

// 正在使用的排最前，其次是有响应的，同类按延迟排序
export function compareOutlets(usedNames) {
  const rank = (outlet) => (usedNames.has(outlet.name) ? 0 : isResponsive(outlet) ? 1 : 2);
  return (left, right) => rank(left) - rank(right) || left.delay_milliseconds - right.delay_milliseconds;
}

// 每个出口正被哪些服务使用
export function indexUsers(snapshot) {
  const users = new Map();
  for (const service of snapshot?.services ?? []) {
    if (service.current) users.set(service.current, [...(users.get(service.current) ?? []), service.name]);
  }
  return users;
}
