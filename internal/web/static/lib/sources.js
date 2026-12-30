import { isResponsive } from "./outlets.js";

const types = { subscription: "订阅", local_proxy: "本机客户端" };

export function sourceType(type) {
  return types[type] ?? type;
}

// 把一项移动 offset 位，超出范围时不变
export function moved(names, name, offset) {
  const index = names.indexOf(name);
  const target = index + offset;
  if (index < 0 || target < 0 || target >= names.length) return names;
  const result = names.toSpliced(index, 1);
  result.splice(target, 0, name);
  return result;
}

export function describeOrder({ is_source_order_custom: isCustom, services }) {
  const waiting = (services ?? []).filter((service) => service.is_reordering).map(({ name }) => name);
  if (waiting.length > 0) return `${waiting.join("、")} 正在按新的顺序检查节点，通过后才换过去，通常不到一分钟。这期间照常使用原来的出口。`;
  return isCustom
    ? "自动选择时，排在上面的来源优先。手动固定的服务不受影响，允许直连的服务仍按配置决定是否先用直连。"
    : "还没有调整过，各个服务按配置文件里自己的顺序选择。用右边的箭头调整后，所有服务都按这里的顺序。";
}

export function describeSource(outlets, users) {
  if (outlets.length === 0) return "没有读到节点";
  const services = [...new Set(outlets.flatMap((outlet) => users.get(outlet.name) ?? []))];
  const parts = [`${outlets.length} 个节点，${outlets.filter(isResponsive).length} 个有响应`];
  if (services.length > 0) parts.push(`${services.join("、")} 正在使用`);
  return parts.join(" · ");
}
