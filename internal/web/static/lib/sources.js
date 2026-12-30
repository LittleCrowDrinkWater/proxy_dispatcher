import { bytes, elapsed } from "./format.js";
import { isResponsive } from "./outlets.js";

// 可以在页面上添加的种类。suggestion 是默认的名称
export const sourceKinds = {
  address: { title: "订阅地址", suggestion: "airport", placeholder: "https://", hint: "机场给的订阅链接。每天自动更新一次，也可以随时手动更新。" },
  links: { title: "节点链接", suggestion: "links", placeholder: "每行一个，例如 vless://、trojan://、ss://", hint: "单独得到的节点，每行粘贴一个。", isLong: true },
  file: { title: "本机上的订阅文件", suggestion: "airport", placeholder: "D:\\clash\\airport.yaml", hint: "Clash 格式的文件，填完整的路径。文件改变后一分钟内自动读取。" },
  local_proxy: { title: "其他代理软件", suggestion: "client", placeholder: "socks5://127.0.0.1:7890", hint: "正在运行的代理软件在本机打开的端口，整个软件算一个出口。" },
};

const kindNames = { address: "在线订阅", links: "节点链接", file: "订阅文件", local_proxy: "代理软件", client: "代理软件" };

export function kindName(kind) {
  return kindNames[kind] ?? kind;
}

export const sourceProblems = {
  source_name_invalid: "名称只能用英文字母、数字和下划线，并且不能是 direct、global 这类保留的名称。",
  source_name_taken: "已经有同名的来源了，请换一个名称。",
  too_many_sources: "来源太多了，最多 20 个。",
  source_configured: "这个来源写在 config.yaml 里，请在文件里修改。",
  source_unknown: "没有这个来源，可能已经删除了，请刷新页面。",
  source_kind_invalid: "这种来源不能这样操作。",
  address_invalid: "订阅地址不对，应该以 https:// 或 http:// 开头。",
  path_invalid: "请填写文件的完整路径，例如 D:\\clash\\airport.yaml。",
  file_unreadable: "读不到这个文件，请检查路径。",
  endpoint_invalid: "地址不对，应该像 socks5://127.0.0.1:7890 这样，包含端口。",
  endpoint_loop: "这是本程序自己的端口，流量会一直绕圈，请填其他代理软件的端口。",
  client_unreachable: "连不上这个端口，请先打开那个代理软件，再检查端口对不对。",
  server_unreachable: "连不上订阅的服务器，直连和经过代理都试过了。请检查地址，或者稍后再试。",
  server_refused: "服务器没有给出订阅，地址可能已经失效，请到机场的网站重新复制，或者稍后再试。",
  no_nodes: "里面没有能用的节点。订阅可能已经到期，或者种类选错了。",
  source_needed: "有服务只能自动选择这个来源，删除后它就没有出口了。请先编辑那个服务，让它可以使用别的来源。",
};

// 用还没有被占用的名称，这样通常不用自己填
export function suggestName(kind, sources) {
  const taken = new Set(sources.map(({ name }) => name.toLowerCase()));
  const { suggestion } = sourceKinds[kind];
  for (let i = 1; ; i += 1) {
    const name = i === 1 ? suggestion : `${suggestion}${i}`;
    if (!taken.has(name)) return name;
  }
}

export function canUpdate({ kind }) {
  return kind === "address" || kind === "file";
}

// 流量、到期时间和更新的情况，没有可说的就返回空字符串
export function describeSubscription({ kind, usage, updated_at: updatedAt, failure }, now = new Date()) {
  const parts = [];
  if (usage) {
    if (usage.total_bytes > 0) parts.push(`流量已用 ${bytes(usage.used_bytes)}，共 ${bytes(usage.total_bytes)}`);
    else if (usage.used_bytes > 0) parts.push(`流量已用 ${bytes(usage.used_bytes)}`);
    if (usage.expires_at) parts.push(describeExpiry(new Date(usage.expires_at), now));
  }
  if (kind === "address" && updatedAt) parts.push(`${elapsed(updatedAt)}前更新`);
  if (failure) parts.push(`更新失败，继续使用原来的节点：${sourceProblems[failure] ?? failure}`);
  return parts.join(" · ");
}

function describeExpiry(expiresAt, now) {
  const date = `${expiresAt.getFullYear()} 年 ${expiresAt.getMonth() + 1} 月 ${expiresAt.getDate()} 日`;
  return expiresAt < now ? `已在 ${date}到期` : `${date}到期`;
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
