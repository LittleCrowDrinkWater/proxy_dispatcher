import { ruleProblems } from "./page_rules.js";
import { preferenceProblems } from "./preferences.js";
import { changeOf, serviceProblems } from "./service_scope.js";
import { sourceProblems } from "./sources.js";
import { transferProblems } from "./transfer.js";
import { updateProblems } from "./update.js";

const problems = {
  400: "地址不对，请输入完整的网址。",
  404: "没有这个服务，可能是配置改过了，请刷新页面。",
  409: "这个出口已经不在候选里了，请选别的。",
  423: "这台电脑的系统代理由管理员统一管理，改动没有生效。",
  451: "直连当前用不了 Claude：所在地区不支持，或者打不开它。请选别的出口。",
  503: "程序还没准备好，请稍后再试。",
};

const disconnected = "连接不上调度程序，操作没有生效。";

export async function read(path) {
  const response = await fetch(path, { signal: AbortSignal.timeout(5000) });
  if (!response.ok) throw new Error(`${path}: ${response.status}`);
  return response.json();
}

export function selectOutlet(service, outlet) {
  return change("PUT", outletPath(service), { outlet });
}

export function releaseOutlet(service) {
  return change("DELETE", outletPath(service));
}

// 空的顺序表示恢复配置里的顺序
export function setSourceOrder(sources) {
  return change("PUT", "api/source_order", { sources }, { known: { 409: "配置里的来源已经变了，请刷新页面后再调整。" } });
}

// 添加之前要下载一次订阅，直连和经过代理各等十几秒
const sourceLimits = { timeout: 90000, known: sourceProblems };

export function addSource(source, content) {
  return change("PUT", sourcePath(source), content, sourceLimits);
}

export function changeSource(source, value) {
  return change("PUT", `${sourcePath(source)}/value`, { value }, sourceLimits);
}

export function updateSource(source) {
  return change("POST", `${sourcePath(source)}/update`, undefined, sourceLimits);
}

export function deleteSource(source) {
  return change("DELETE", sourcePath(source), undefined, sourceLimits);
}

// 匹配同样流量的规则会被取代，所以也用来改变去向
export function savePageRule(rule) {
  return change("PUT", "api/page_rules", rule, { known: ruleProblems });
}

export function deletePageRule({ kind, value }) {
  return change("DELETE", `api/page_rules/${kind}/${encodeURIComponent(value)}`);
}

export function deletePageRules() {
  return change("DELETE", "api/page_rules");
}

// 内容为空时恢复配置文件里的设置
export function changeService(service, settings) {
  return change("PUT", `${servicePath(service)}/settings`, settings, { known: serviceProblems });
}

// 只改 draft 里的部分，其余设置原样保留
export async function adjustService(service, draft) {
  let settings;
  try {
    settings = (await read("api/service_settings")).find(({ name }) => name === service);
  } catch {
    return disconnected;
  }
  return settings ? changeService(service, changeOf(settings, draft)) : problems[404];
}

export function addService(service) {
  return change("PUT", servicePath(service), undefined, { known: serviceProblems });
}

export function renameService(service, name) {
  return change("PUT", `${servicePath(service)}/name`, { name }, { known: serviceProblems });
}

export function deleteService(service) {
  return change("DELETE", servicePath(service), undefined, { known: serviceProblems });
}

// 保存前会试一遍新的设置，第一次打开国内直连时还要下载 IP 数据库，所以时间放得很宽
export function savePreferences(values) {
  return change("PUT", "api/preferences", values, { timeout: 180000, known: preferenceProblems });
}

export function resetPreferences() {
  return change("DELETE", "api/preferences", undefined, { timeout: 180000, known: preferenceProblems });
}

export async function exportConfiguration(hours) {
  const { response, problem } = await send("POST", "api/configuration_export", { valid_hours: hours }, { known: transferProblems });
  return { file: problem ? null : await response.json(), problem };
}

// 和保存设置一样要先试一遍
export async function importConfiguration(file) {
  const { response, problem } = await send("POST", "api/configuration_import", file, { timeout: 180000, known: transferProblems });
  return { report: problem ? null : await response.json(), problem };
}

// 同时点了几个时依次测量，所以时间放得很宽
export function measureSpeed(outlet) {
  return change("POST", "api/speed", { outlet }, { timeout: 60000, known: { 404: "这个出口已经不在了。", 502: "没有测出来，节点可能不通。" } });
}

export function closeConnection(id) {
  return change("DELETE", `api/connections/${encodeURIComponent(id)}`);
}

export function closeConnections() {
  return change("DELETE", "api/connections");
}

export function setSystemProxy(isOn) {
  return change("PUT", "api/system_proxy", { is_on: isOn });
}

export function setAutostart(isOn) {
  return change("PUT", "api/autostart", { is_on: isOn });
}

// 每次都要等用户在 Windows 的提示里授权
export function setBrowserProtection(isOn) {
  return change("PUT", "api/browser_protection", { is_on: isOn }, { timeout: 180000, known: { 403: "没有得到管理员权限，设置没有改变。" } });
}

export async function checkPrivacy() {
  const { response, problem } = await send("POST", "api/privacy_check");
  return { report: problem ? null : await response.json(), problem };
}

export async function describeAddresses(addresses) {
  const { response, problem } = await send("POST", "api/address_regions", { addresses });
  return { regions: problem ? [] : await response.json(), problem };
}

// 经过代理和直连各等二十秒
export async function findLatestRelease() {
  const { response, problem } = await send("POST", "api/latest_release", undefined, { timeout: 45000, known: updateProblems });
  return { release: problem ? null : await response.json(), problem };
}

export function startUpdate(version) {
  return change("POST", "api/update", { version }, { known: updateProblems });
}

export function exitProgram() {
  return change("POST", "api/exit");
}

const tunProblems = {
  403: "没有得到管理员权限，TUN 没有打开。需要时可以再试一次。",
  409: "其他程序的虚拟网卡正开着，请先关掉它。",
};

// 第一次打开时要等用户在 Windows 的提示里授权，所以时间放得很宽
export function setTun(isOn) {
  return change("PUT", "api/tun", { is_on: isOn }, { timeout: 180000, known: tunProblems });
}

export function checkNow() {
  return change("POST", "api/check");
}

export async function visitSites(addresses) {
  const { response, problem } = await send("POST", "api/visits", { addresses });
  return { results: problem ? [] : await response.json(), problem };
}

function sourcePath(source) {
  return `api/sources/${encodeURIComponent(source)}`;
}

function servicePath(service) {
  return `api/services/${encodeURIComponent(service)}`;
}

function outletPath(service) {
  return `${servicePath(service)}/outlet`;
}

// 成功时返回空字符串，失败时返回给用户看的原因
async function change(method, path, body, limits) {
  return (await send(method, path, body, limits)).problem;
}

async function send(method, path, body, { timeout = 30000, known = {} } = {}) {
  try {
    const options = { method, signal: AbortSignal.timeout(timeout) };
    if (body) options.body = JSON.stringify(body);
    const response = await fetch(path, options);
    if (response.ok) return { response, problem: "" };
    const reason = (await response.text()).trim();
    return { response, problem: known[reason] ?? known[response.status] ?? problems[response.status] ?? `操作失败：${reason}` };
  } catch {
    return { problem: disconnected };
  }
}
