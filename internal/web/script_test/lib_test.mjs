import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { withSpeeds } from "../static/lib/connections.js";
import { bytes } from "../static/lib/format.js";
import { describeEvent, describeOutlet, describeRule } from "../static/lib/labels.js";
import { canSetRule, decodeTarget, describeTraffic, encodeTarget, rulesOf, sortRules, suggestRules, targetOptions } from "../static/lib/page_rules.js";
import { changedFields, explainFailure, formOf, preferenceProblems, readForm } from "../static/lib/preferences.js";
import { describeDNS, describeExit, describeLocation, describeProtection, describeTimeZone, describeWebRTC } from "../static/lib/privacy.js";
import { describeAutostart, describeVersion } from "../static/lib/program.js";
import { countryTitle } from "../static/lib/regions.js";
import { changeOf, countUses, deletionLabel, groupByRegion, nodeUse, renameProblem, serviceProblems, useOf, withNode, withRegion, withWholeSource } from "../static/lib/service_scope.js";
import { describeSpeed } from "../static/lib/outlets.js";
import { describeOrder, describeSource, describeSubscription, moved, sourceKinds, sourceProblems, suggestName } from "../static/lib/sources.js";
import { speedScale } from "../static/lib/speed_scale.js";
import { describeReport, readTransfer, transferFileName, transferProblems } from "../static/lib/transfer.js";
import { describeFailure, describeProgress, updateProblems } from "../static/lib/update.js";
import { collectNotices, describeOverall, describeSystemProxy, describeTun } from "../static/lib/summary.js";

test("unknown country codes are shown as they are", () => {
  assert.equal(countryTitle("SG"), "新加坡");
  assert.equal(countryTitle("T1"), "T1");
});

test("sizes keep at most three digits", () => {
  const expected = [[0, "0 B"], [999, "999 B"], [1000, "0.98 KB"], [1024 * 9.996, "10.0 KB"], [1024 * 99.96, "100 KB"], [1024 * 1023, "1.00 MB"], [-5, "0 B"]];
  for (const [amount, text] of expected) assert.equal(bytes(amount), text);
});

test("the speed scale covers the peak with a few round steps", () => {
  assert.equal(speedScale(0).maximum, 8 * 1024);
  for (const peak of [9000, 700 * 1024, 1.2 * 1024 ** 2, 87 * 1024 ** 2, 3 * 1024 ** 3]) {
    const { maximum, ticks } = speedScale(peak);
    assert.ok(maximum >= peak && maximum <= peak * 2.6, `${peak} is drawn on a scale of ${maximum}`);
    assert.ok(ticks.length >= 2 && ticks.length <= 5, `${ticks.length} ticks for ${peak}`);
    assert.equal(ticks.at(-1).value, maximum);
  }
});

test("speeds come from the traffic since the last reading", () => {
  const connections = [{ id: "known", upload: 300, download: 5000 }, { id: "new", upload: 10, download: 400 }];
  const previous = { at: 1000, totals: new Map([["known", { upload: 100, download: 1000 }]]) };
  const [known, added] = withSpeeds(connections, previous, 3000);
  assert.deepEqual([known.upload_speed, known.download_speed], [100, 2000]);
  assert.deepEqual([added.upload_speed, added.download_speed], [5, 200]);
  const [first] = withSpeeds(connections, { at: 0, totals: new Map() }, 3000);
  assert.equal(first.download_speed, 0, "the age of the first reading is unknown");
});

test("the overall state names the most serious problem", () => {
  const outlets = [{ name: "ninja", verdict: "healthy" }, { name: "airport/a", verdict: "not_proxied" }];
  const sources = [{ name: "ninja" }, { name: "airport" }];
  const snapshot = (changes) => ({ phase: "running", outlets, sources, services: [{ name: "global", current: "ninja" }], ...changes });
  assert.equal(describeOverall(snapshot({}), true).tone, "good");
  assert.equal(describeOverall(snapshot({}), false).text, "程序没有运行");
  assert.equal(describeOverall(snapshot({ services: [{ name: "global", current: "airport/a" }] }), true).tone, "warning");
  assert.equal(describeOverall(snapshot({ services: [{ name: "global", current: "" }] }), true).tone, "critical");
  assert.equal(describeOverall(snapshot({ services: [{ name: "global", current: "" }], phase: "checking" }), true).tone, "idle");
  assert.equal(describeOverall(snapshot({ is_offline: true }), true).text, "网络断开");
  assert.equal(describeOverall(null, true).text, "正在启动");
});

test("rejected services and active virtual adapters are announced", () => {
  const snapshot = { phase: "running", sources: [{ name: "ninja" }], services: [{ name: "global", current: "" }], active_tun_sources: ["ninja"] };
  assert.deepEqual(collectNotices(snapshot, true).map(([tone]) => tone), ["critical", "warning"]);
  assert.equal(collectNotices({ phase: "running", services: null, active_tun_sources: null }, true).length, 0);
  assert.equal(collectNotices(null, false).length, 1);
});

test("the first start asks for a source instead of reporting a failure", () => {
  const snapshot = { phase: "running", sources: [], services: [{ name: "global", current: "" }, { name: "claude", current: "" }] };
  assert.deepEqual(describeOverall(snapshot, true), { tone: "warning", text: "还没有来源" });
  const notices = collectNotices(snapshot, true);
  assert.equal(notices.length, 1);
  assert.match(notices[0][1], /概览页添加/);
  const direct = { ...snapshot, outlets: [{ name: "direct", verdict: "healthy" }], services: [{ name: "global", current: "direct" }] };
  assert.equal(describeOverall(direct, true).tone, "good", "a service that only uses the direct route needs no source");
  assert.equal(collectNotices(direct, true).length, 0);
});

test("the program explains its version and where the autostart points to", () => {
  assert.equal(describeVersion("v1.2.0"), "v1.2.0");
  assert.equal(describeVersion("dev-fedcba9"), "自行编译，提交 fedcba9");
  assert.equal(describeVersion("dev"), "自行编译");
  assert.match(describeAutostart({ state: "other", program: "C:\\old\\proxy_dispatcher.exe" }), /C:\\old\\proxy_dispatcher\.exe/);
  for (const state of ["on", "off"]) assert.match(describeAutostart({ state, program: "" }), /任务管理器/);
});

test("port conflicts say which program to close", () => {
  const conflict = (program) => ({ phase: "starting", services: null, listen_port_conflict: { port: 17900, program } });
  assert.equal(describeOverall(conflict("clash.exe"), true).tone, "critical");
  assert.match(collectNotices(conflict("clash.exe"), true)[0][1], /17900.*clash\.exe.*设置/);
  assert.match(collectNotices(conflict(""), true)[0][1], /Windows/);
  const [[tone, text]] = collectNotices({ phase: "running", services: [], page_conflict: { port: 17901, program: "other.exe" } }, true);
  assert.equal(tone, "warning");
  assert.match(text, /17901.*other\.exe/);
});

test("losing the connection while restarting is not a failure", () => {
  const snapshot = { phase: "running", services: [], outlets: [] };
  assert.equal(describeOverall(snapshot, false, true).tone, "idle");
  assert.deepEqual(collectNotices(snapshot, false, true).map(([tone]) => tone), ["idle"]);
});

test("the settings form keeps what was typed", () => {
  const values = { listen_port: 17900, web_port: 17901, tray_icon: true, interface_name: "", direct_dns: ["223.5.5.5", "1.1.1.1"] };
  const form = formOf(values);
  assert.equal(form.direct_dns, "223.5.5.5 1.1.1.1");
  assert.deepEqual(changedFields(readForm(form), values), []);
  const typed = readForm({ ...form, listen_port: " 18000 ", web_port: "17901a", direct_dns: " 223.5.5.5，https://1.1.1.1/dns-query " });
  assert.deepEqual([typed.listen_port, typed.web_port, typed.direct_dns], [18000, 0, ["223.5.5.5", "https://1.1.1.1/dns-query"]]);
  assert.deepEqual(changedFields(typed, values), ["listen_port", "web_port", "direct_dns"]);
  assert.deepEqual(readForm({ ...form, direct_dns: "  " }).direct_dns, []);
});

test("a failure explains itself when the reason is known", () => {
  assert.equal(explainFailure("the settings saved on the page are not used: ports_equal"), preferenceProblems.ports_equal);
  assert.match(explainFailure("core did not become ready"), /core did not become ready/);
});

test("the tun text says what to do next", () => {
  const cases = [
    [{ state: "on", other_adapter: "", problem: "" }, "good", /全机流量/],
    [{ state: "on", other_adapter: "ninja-tun", problem: "" }, "warning", /ninja-tun/],
    [{ state: "starting", other_adapter: "", problem: "" }, "idle", /正在打开/],
    [{ state: "off", other_adapter: "", problem: "" }, "idle", /不用逐个设置/],
    [{ state: "off", other_adapter: "ninja-tun", problem: "" }, "idle", /ninja-tun.*关掉/],
    [{ state: "waiting", other_adapter: "ninja-tun", problem: "" }, "warning", /ninja-tun.*关掉/],
    [{ state: "waiting", other_adapter: "", problem: "" }, "warning", /连上网络/],
    [{ state: "failed", other_adapter: "", problem: "access denied" }, "critical", /access denied/],
  ];
  for (const [tun, tone, text] of cases) {
    const described = describeTun(tun, false);
    assert.equal(described.tone, tone);
    assert.match(described.text + described.note, text);
  }
  assert.match(describeTun(cases[2][0], true).note, /授权/);
});

test("the system proxy text says where the traffic goes", () => {
  const cases = [
    [{ state: "on", server: "127.0.0.1:17900" }, "good", /都经过这里/],
    [{ state: "off", server: "" }, "idle", /不经过这里/],
    [{ state: "off", server: "127.0.0.1:7890" }, "idle", /其他程序（127\.0\.0\.1:7890）/],
    [{ state: "replaced", server: "127.0.0.1:7890" }, "warning", /改成了 127\.0\.0\.1:7890/],
    [{ state: "replaced", server: "" }, "warning", /在别处被关闭/],
  ];
  for (const [proxy, tone, text] of cases) {
    const described = describeSystemProxy(proxy);
    assert.equal(described.tone, tone);
    assert.match(described.text, text);
  }
});

test("moving away from a defective outlet is shown as a warning with its reason", () => {
  const event = (reason) => describeEvent({ kind: "switched", service: "global", from: "ninja/a", to: "ninja/b", reason });
  for (const reason of ["current_outlet_failed", "current_outlet_unstable", "current_outlet_misses_sites"]) {
    assert.equal(event(reason).tone, "warning", reason);
    assert.notEqual(event(reason).note, reason, "the reason has no text");
  }
  assert.equal(event("faster_outlet_found").tone, "good");
  assert.equal(event("source_order_changed").note, "来源的优先顺序变了");
  assert.equal(event("direct_region_unsupported").note, "直连当前用不了 Claude");
  assert.deepEqual(describeOutlet({ verdict: "unstable" }), { tone: "warning", text: "时好时坏" });
  assert.deepEqual(describeOutlet({ verdict: "healthy", recent_incidents: 0 }), { tone: "good", text: "正常" });
  assert.deepEqual(describeOutlet({ verdict: "healthy", recent_incidents: 2 }), { tone: "good", text: "正常，近期故障 2 次" });
});

test("a source moves by one place and stops at the ends", () => {
  const names = ["airport", "ninja", "links"];
  assert.deepEqual(moved(names, "ninja", -1), ["ninja", "airport", "links"]);
  assert.deepEqual(moved(names, "ninja", 1), ["airport", "links", "ninja"]);
  for (const [name, offset] of [["airport", -1], ["links", 1], ["missing", 1]]) assert.deepEqual(moved(names, name, offset), names);
  assert.deepEqual(names, ["airport", "ninja", "links"], "the original order must not change");
});

test("the order text says which services are still being moved", () => {
  const services = [{ name: "claude", is_reordering: true }, { name: "company", is_reordering: false }];
  assert.match(describeOrder({ is_source_order_custom: true, services }), /^claude 正在按新的顺序/);
  assert.match(describeOrder({ is_source_order_custom: true, services: null }), /上面的来源优先/);
  assert.match(describeOrder({ is_source_order_custom: false, services: [] }), /还没有调整过/);
});

test("a folded source tells how many nodes respond and who uses them", () => {
  const outlets = [{ name: "ninja/a", verdict: "healthy" }, { name: "ninja/b", verdict: "", delay_milliseconds: 90 }, { name: "ninja/c", verdict: "unreachable", delay_milliseconds: 90 }];
  assert.equal(describeSource(outlets, new Map([["ninja/a", ["claude", "global"]], ["ninja/b", ["global"]]])), "3 个节点，2 个有响应 · claude、global 正在使用");
  assert.equal(describeSource([outlets[1]], new Map()), "1 个节点，1 个有响应");
  assert.equal(describeSource([], new Map()), "没有读到节点");
});

test("a subscription tells its traffic, expiry and failed updates", () => {
  const now = new Date(2026, 11, 30, 12);
  const usage = { used_bytes: 3 * 1024 ** 3, total_bytes: 100 * 1024 ** 3, expires_at: new Date(2027, 0, 31, 8).toISOString() };
  assert.equal(describeSubscription({ kind: "address", usage, failure: "" }, now), "流量已用 3.00 GB，共 100 GB · 2027 年 1 月 31 日到期");
  assert.equal(describeSubscription({ kind: "address", usage: { ...usage, expires_at: new Date(2026, 10, 1).toISOString(), total_bytes: 0 }, failure: "" }, now), "流量已用 3.00 GB · 已在 2026 年 11 月 1 日到期");
  assert.match(describeSubscription({ kind: "address", usage: null, updated_at: new Date().toISOString(), failure: "server_refused" }), /^0 秒前更新 · 更新失败，继续使用原来的节点：服务器没有给出订阅/);
  assert.equal(describeSubscription({ kind: "file", usage: null, updated_at: now.toISOString(), failure: "" }), "");
  assert.equal(describeSubscription({ kind: "client", usage: null, failure: "" }), "");
});

test("speeds keep one decimal only when they are slow", () => {
  const measured_at = new Date(Date.now() - 180000).toISOString();
  assert.equal(describeSpeed({ bits_per_second: 38400000, measured_at }), "网速 38 Mbps · 3 分钟前");
  assert.equal(describeSpeed({ bits_per_second: 940000, measured_at }), "网速 0.9 Mbps · 3 分钟前");
  assert.equal(describeSpeed(undefined), "网速没有测过");
});

test("suggested names are not taken", () => {
  assert.equal(suggestName("address", []), "airport");
  assert.equal(suggestName("file", [{ name: "Airport" }, { name: "airport2" }]), "airport3");
  assert.equal(suggestName("local_proxy", [{ name: "airport" }]), "client");
});

test("every problem of a source is explained", () => {
  const declared = readFileSync(new URL("../../settings/problem.go", import.meta.url), "utf8");
  const codesOf = (text) => [...text.matchAll(/Problem\s*=\s*"(\w+)"/g)].map(([, code]) => code);
  const [forSources, forTransfers] = declared.split("添加和更新来源时的问题")[1].split("导入其他电脑的设置时的问题");
  const codes = codesOf(forSources);
  assert.equal(codesOf(forTransfers).length, 2);
  assert.deepEqual(codesOf(declared).filter((code) => !transferProblems[code]), []);
  assert.ok(codes.length > 10);
  assert.deepEqual(codes.filter((code) => !sourceProblems[code]), []);
  const kinds = [...readFileSync(new URL("../../settings/source_kind.go", import.meta.url), "utf8").matchAll(/SourceKind\s*=\s*"(\w+)"/g)].map(([, kind]) => kind);
  assert.deepEqual(kinds.filter((kind) => kind !== "client").sort(), Object.keys(sourceKinds).sort());
});

test("rules are suggested from what a connection shows", () => {
  const values = (connection) => suggestRules(connection).map(({ kind, value }) => `${kind} ${value}`);
  assert.deepEqual(values({ host: "Api.Example.com", process: "chrome.exe" }), ["site example.com", "site api.example.com", "program chrome.exe"]);
  assert.deepEqual(values({ host: "example.com", process: "" }), ["site example.com"]);
  assert.deepEqual(values({ host: "www.shop.com.cn", process: "" }), ["site shop.com.cn", "site www.shop.com.cn"]);
  assert.deepEqual(values({ host: "203.0.113.9", process: "a.exe" }), ["network 203.0.113.9", "program a.exe"]);
  assert.deepEqual(values({ host: "2001:db8::1", process: "" }), ["network 2001:db8::1"]);
  assert.deepEqual(values({ host: "printer", process: "" }), []);
});

test("connections that no rule can move are not offered", () => {
  assert.equal(canSetRule({ rule_kind: "ProcessName", rule_value: "ninja.exe" }), false);
  assert.equal(canSetRule({ rule_kind: "GeoIP", rule_value: "LAN" }), false);
  assert.equal(canSetRule({ rule_kind: "GeoIP", rule_value: "cn" }), true);
  assert.equal(canSetRule({ rule_kind: "Match", rule_value: "" }), true);
});

test("targets survive being shown in a list", () => {
  const options = targetOptions([{ name: "claude" }, { name: "direct" }]);
  assert.deepEqual(options.map(([, title]) => title), ["claude", "direct", "直连", "屏蔽"]);
  for (const [target] of options) assert.equal(encodeTarget(decodeTarget(target)), target);
  // 服务可以叫 direct，不能和直连混淆
  assert.deepEqual(decodeTarget(options[1][0]), { action: "service", service: "direct" });
});

test("page rules are listed by kind and described with their number", () => {
  const sorted = sortRules([{ kind: "network", value: "1.0.0.0/8" }, { kind: "site", value: "b.com" }, { kind: "program", value: "a.exe" }, { kind: "site", value: "a.com" }]);
  assert.deepEqual(sorted.map(({ value }) => value), ["a.com", "b.com", "a.exe", "1.0.0.0/8"]);
  assert.deepEqual(describeRule("PageRules", "site", 3), { text: "我添加的规则：网站", note: "共 3 条" });
});

const nodes = [["ninja", "日本 A", "JP"], ["ninja", "日本 B", "JP"], ["ninja", "香港", "HK"], ["airport", "日本 1", "JP"], ["airport", "constructor", ""]].map(([source, label, region]) => ({ source, label, region, name: `${source}/${label}` }));
const baseScope = { direct: "never", sources: { ninja: { others: "never", regions: { JP: "automatic", HK: "manual" }, nodes: { "日本 B": "never" } }, airport: { others: "automatic", regions: null, nodes: null } } };

test("nodes follow their own setting, then their region, then the rest", () => {
  const usesOf = (scope) => nodes.map((node) => useOf(scope.sources[node.source], node));
  assert.deepEqual(usesOf(baseScope), ["automatic", "never", "manual", "automatic", "automatic"]);
  assert.deepEqual(usesOf(withRegion(baseScope, "ninja", "JP", "manual", nodes)), ["manual", "manual", "manual", "automatic", "automatic"]);
  assert.deepEqual(usesOf(withRegion(baseScope, "airport", "", "never", nodes)), ["automatic", "never", "manual", "never", "never"]);
  assert.deepEqual(usesOf(withNode(baseScope, "ninja", "日本 B", "")), ["automatic", "automatic", "manual", "automatic", "automatic"]);
  assert.deepEqual(usesOf(withNode(baseScope, "airport", "日本 1", "manual")), ["automatic", "never", "manual", "manual", "automatic"]);
  assert.deepEqual(usesOf(withWholeSource(baseScope, "ninja", "automatic")), ["automatic", "automatic", "automatic", "automatic", "automatic"]);
  assert.equal(nodeUse(baseScope.sources.ninja, "日本 B"), "never");
  assert.equal(nodeUse(baseScope.sources.airport, "constructor"), "");
});

test("regions Claude does not support are never counted as usable", () => {
  assert.deepEqual(countUses(baseScope, nodes, null), { automatic: 3, manual: 1, never: 1 });
  assert.deepEqual(countUses(baseScope, nodes, ["HK"]), { automatic: 3, manual: 0, never: 2 });
});

test("the largest region comes first and unknown nodes last", () => {
  assert.deepEqual(groupByRegion(nodes).map(([region, members]) => [region, members.length]), [["JP", 3], ["HK", 1], ["", 1]]);
  assert.deepEqual(groupByRegion([]), [["", []]]);
});

test("only what the user changed stops following the configuration", () => {
  const settings = { policy: "sticky", sensitivity: "standard", scope: baseScope, is_policy_custom: false, is_scope_custom: false };
  assert.deepEqual(changeOf(settings, { policy: "prefer_order" }), { policy: "prefer_order", sensitivity: "standard", scope: null });
  assert.deepEqual(changeOf(settings, { sensitivity: "stable" }), { policy: "", sensitivity: "stable", scope: null });
  assert.deepEqual(changeOf({ ...settings, is_policy_custom: true, sensitivity: "sensitive" }, { scope: baseScope }), { policy: "sticky", sensitivity: "sensitive", scope: baseScope });
});

test("a service card lists the traffic from the configuration and the page", () => {
  const rules = [
    { kind: "program", value: "game.exe", action: "service", service: "video", problem: "" },
    { kind: "site", value: "b.com", action: "service", service: "video", problem: "" },
    { kind: "site", value: "a.com", action: "service", service: "other", problem: "" },
    { kind: "site", value: "claude.ai", action: "service", service: "video", problem: "region_unchecked" },
    { kind: "site", value: "c.com", action: "direct", service: "", problem: "" },
  ];
  assert.deepEqual(rulesOf("video", rules).map(({ value }) => value), ["b.com", "claude.ai", "game.exe"]);
  assert.deepEqual(rulesOf("video", null), []);
  assert.equal(describeTraffic({ name: "video", domains: null }, rules), "b.com、game.exe");
  assert.equal(describeTraffic({ name: "claude", domains: ["claude.ai"] }, rules), "claude.ai");
  assert.equal(describeTraffic({ name: "global", domains: null, is_default: true }, null), "其他所有国外网站");
  assert.equal(describeTraffic({ name: "other", domains: ["1", "2", "3", "4", "5"], is_default: true }, rules), "1、2、3、4、5 等 6 项，以及其他所有国外网站");
  assert.match(describeTraffic({ name: "empty", domains: null }, rules), /还没有指定/);
});

test("a new name is checked before anything is saved", () => {
  const services = [{ name: "global" }, { name: "video" }];
  assert.equal(renameProblem("video", "video", services), "");
  assert.equal(renameProblem("video", "Video", services), "");
  assert.equal(renameProblem("video", "films", services), "");
  assert.equal(renameProblem("video", "chat gpt", services), "");
  assert.equal(renameProblem("video", "chat  gpt", services), serviceProblems.name_invalid);
  assert.equal(renameProblem("video", "GLOBAL", services), serviceProblems.name_taken);
  assert.equal(renameProblem("video", "电影", services), serviceProblems.name_invalid);
  assert.equal(renameProblem("video", "", services), serviceProblems.name_invalid);
});

test("only addresses away from the exit count as a leak", () => {
  const open = (region) => ({ is_private: false, region });
  const local = { is_private: true, region: "" };
  const cases = [
    [[], "JP", "good"],
    [[open("JP")], "JP", "good"],
    [[local], "JP", "warning"],
    [[open("JP"), local], "JP", "warning"],
    [[open("JP"), open("CN"), local], "JP", "critical"],
    [[open("")], "JP", "critical"],
    [[open("")], "", "critical"],
    [null, "JP", "idle"],
  ];
  for (const [addresses, region, tone] of cases) assert.equal(describeWebRTC(addresses, region, false).tone, tone, JSON.stringify(addresses));
  assert.match(describeWebRTC([open("CN"), open("CN")], "JP", true).text, /（中国）/);
  assert.notEqual(describeWebRTC([], "JP", true).note, describeWebRTC([], "JP", false).note);
});

test("time zones are compared by their offset at that moment", () => {
  const winter = new Date("2027-01-01T12:00:00Z");
  const summer = new Date("2027-07-01T12:00:00Z");
  assert.equal(describeTimeZone("Asia/Hong_Kong", "TW", winter).tone, "good");
  assert.equal(describeTimeZone("Asia/Hong_Kong", "JP", winter).tone, "warning");
  assert.equal(describeTimeZone("America/New_York", "US", winter).tone, "good");
  // 加纳没有夏令时，只在冬天和伦敦的时差相同
  assert.equal(describeTimeZone("Europe/London", "GH", winter).tone, "good");
  assert.equal(describeTimeZone("Europe/London", "GH", summer).tone, "warning");
  assert.match(describeTimeZone("UTC", "GB", winter).text, /^UTC\+00:00/);
  for (const region of ["", "T1", "unknown"]) assert.equal(describeTimeZone("Asia/Tokyo", region, winter).tone, "idle");
});

test("the exit, dns and location are judged by what websites learn", () => {
  assert.equal(describeExit({ address: "", region: "", outlet: "" }).tone, "critical");
  assert.equal(describeExit({ address: "198.51.100.7", region: "CN", outlet: "direct" }).tone, "warning");
  assert.equal(describeExit({ address: "198.51.100.7", region: "JP", outlet: "airport/a" }).text, "198.51.100.7 · 日本");
  assert.equal(describeDNS({ dns_route: "node", dns_region: "", region: "JP" }).tone, "good");
  assert.match(describeDNS({ dns_route: "proxy", dns_region: "JP", region: "JP" }).note, /你在日本/);
  const direct = describeDNS({ dns_route: "direct", dns_region: "CN", region: "JP" });
  assert.equal(direct.tone, "warning");
  assert.match(direct.note, /你在中国/);
  assert.doesNotMatch(describeDNS({ dns_route: "direct", dns_region: "", region: "JP" }).note, /推断/);
  for (const [route, advice] of [["proxy", /换一个节点/], ["direct", /直连使用的 DNS/]]) {
    const failing = describeDNS({ dns_route: route, dns_region: "", is_dns_failing: true, region: "JP" });
    assert.equal(failing.tone, "critical");
    assert.match(failing.note, advice);
  }
  assert.equal(describeLocation("unsupported"), null);
  assert.equal(describeLocation("on").tone, "warning");
});

test("the browser protection explains what the user has to do", () => {
  assert.match(describeProtection("off", true).note, /点「是」/);
  assert.equal(describeProtection("on", false).tone, "good");
  assert.equal(describeProtection("managed", false).tone, "warning");
  assert.match(describeProtection("off", false).note, /真实的 IP/);
});

test("files of other computers are checked before they are sent", () => {
  const now = new Date("2027-01-01T12:00:00Z");
  const file = { format: "proxy_dispatcher_configuration_1", expires_at: "2027-01-01T12:00:01Z" };
  assert.deepEqual(readTransfer(JSON.stringify(file), now), { file, problem: "" });
  for (const text of ["", "text", "null", "[]", '{"format":"other"}']) {
    assert.equal(readTransfer(text, now).problem, transferProblems.transfer_invalid, text);
  }
  for (const expiresAt of ["2027-01-01T12:00:00Z", "", undefined, "text"]) {
    assert.equal(readTransfer(JSON.stringify({ ...file, expires_at: expiresAt }), now).problem, transferProblems.transfer_expired);
  }
  assert.match(transferFileName("2027-01-01T12:00:00Z"), /^proxy_dispatcher_2027010[12]_\d{4}\.json$/);
  assert.deepEqual(describeReport({ static_sources: [], program_sources: [], backup_directory: "" }), []);
  const parts = describeReport({ static_sources: ["airport"], program_sources: ["ninja"], backup_directory: "D:\\backup" });
  assert.equal(parts.length, 3);
  assert.match(parts[0], /^ninja /);
  assert.match(parts[1], /^airport /);
});

test("deleting a service says what is lost", () => {
  assert.equal(deletionLabel({ is_added: true }, 0), "再点一次删除");
  assert.equal(deletionLabel({ is_added: true }, 2), "再点一次删除，指向它的 2 条规则会失效");
  assert.match(deletionLabel({ is_added: false }, 0), /恢复$/);
});

test("every step and problem of an update is explained", () => {
  const declared = readFileSync(new URL("../../status/update_problem.go", import.meta.url), "utf8");
  const codes = [...declared.matchAll(/UpdateProblem\s*=\s*"(\w+)"/g)].map(([, code]) => code);
  assert.deepEqual(codes.sort(), Object.keys(updateProblems).sort());
  const update = { stage: "downloading", version: "v1.3.0", received: 1048576, total: 31457280 };
  assert.match(describeProgress(update), /1(\.0+)? MB \/ 30(\.0+)? MB/);
  assert.doesNotMatch(describeProgress({ ...update, total: -1 }), /\//);
  for (const stage of ["checking", "replacing"]) assert.match(describeProgress({ ...update, stage }), /v1\.3\.0/);
  assert.equal(describeFailure({ problem: "", version: "" }), "");
  assert.match(describeFailure({ problem: "update_damaged", version: "v1.3.0" }), /^更新到 v1\.3\.0 没有成功/);
});

test("every problem of a service is explained", () => {
  const declared = readFileSync(new URL("../../scope/problem.go", import.meta.url), "utf8");
  const codes = [...declared.matchAll(/Problem\s*=\s*"(\w+)"/g)].map(([, code]) => code);
  assert.ok(codes.length > 5);
  assert.deepEqual(codes.filter((code) => !serviceProblems[code]), []);
});
