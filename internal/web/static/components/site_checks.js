import { html, useState } from "../vendor/htm_preact.js";
import { visitSites } from "../lib/api.js";
import { clock } from "../lib/format.js";
import { outletTitle } from "../lib/labels.js";
import { displayName } from "../lib/outlets.js";
import { countryTitle } from "../lib/regions.js";
import { Icon } from "./icons.js";
import { Mark } from "./state_mark.js";

// 以 cdn-cgi/trace 结尾的地址会返回网站看到的国家或地区
const commonSites = [
  ["Google", "https://www.google.com/generate_204"],
  ["YouTube", "https://www.youtube.com/generate_204"],
  ["GitHub", "https://github.com/"],
  ["X", "https://x.com/"],
  ["ChatGPT", "https://chatgpt.com/cdn-cgi/trace"],
  ["Claude", "https://claude.ai/cdn-cgi/trace"],
  ["百度", "https://www.baidu.com/"],
  ["哔哩哔哩", "https://www.bilibili.com/"],
];

// 切换到别的页面再回来时，上次的结果还在
let remembered = { results: new Map(), testedAt: null, custom: null };

export function SiteChecks({ outlets }) {
  const [state, setState] = useState(remembered);
  const [address, setAddress] = useState("");
  const [running, setRunning] = useState("");
  const [problem, setProblem] = useState("");
  const update = (changes) => {
    remembered = { ...remembered, ...changes };
    setState(remembered);
  };
  const run = async (kind, addresses, accept) => {
    setRunning(kind);
    const { results, problem: reason } = await visitSites(addresses);
    setRunning("");
    setProblem(reason);
    if (!reason) accept(results);
  };
  const testCommon = () => run("common", commonSites.map(([, site]) => site), (results) => update({ results: new Map(results.map((result) => [result.address, result])), testedAt: new Date() }));
  const testCustom = (event) => {
    event.preventDefault();
    const target = /^https?:\/\//i.test(address.trim()) ? address.trim() : `https://${address.trim()}`;
    run("custom", [target], ([result]) => update({ custom: result }));
  };
  return html`
    <section class="card" aria-labelledby="sites_title">
      <div class="card_head">
        <h2 id="sites_title">网站测试</h2>
        <button type="button" class="button" disabled=${running !== ""} onClick=${testCommon}><${Icon} name="refresh" />${running === "common" ? "测试中…" : "测试"}</button>
      </div>
      <ul class="sites">
        ${commonSites.map(([name, site]) => html`<${Site} key=${site} name=${name} result=${state.results.get(site)} outlets=${outlets} />`)}
      </ul>
      <form class="inline_form" onSubmit=${testCustom}>
        <input type="text" inputmode="url" placeholder="其他网址，例如 example.com" aria-label="要测试的网址" value=${address} onInput=${(event) => setAddress(event.currentTarget.value)} />
        <button type="submit" class="button" disabled=${running !== "" || address.trim() === ""}>${running === "custom" ? "测试中…" : "看它走哪里"}</button>
      </form>
      ${state.custom && html`<ul class="sites sites_custom"><${Site} name=${new URL(state.custom.address).hostname} result=${state.custom} outlets=${outlets} /></ul>`}
      ${problem && html`<p role="alert">${problem}</p>`}
      <p class="muted card_note">${state.testedAt ? `${clock(state.testedAt)} 测试。` : ""}只说明能不能连上，不代表账号可用。</p>
    </section>`;
}

function Site({ name, result, outlets }) {
  const isOpen = result && result.status_code > 0 && result.status_code < 500;
  return html`
    <li>
      <${Mark} tone=${!result ? "idle" : isOpen ? "good" : "critical"} />
      <span class="site_name">${name}</span>
      <span class="number">${describeResult(result, isOpen)}</span>
      <span class="muted site_route">${isOpen ? describeRoute(result, outlets) : ""}</span>
    </li>`;
}

function describeResult(result, isOpen) {
  if (!result) return "未测试";
  if (isOpen) return `${result.duration_milliseconds} ms`;
  if (result.status_code > 0) return `错误 ${result.status_code}`;
  return result.is_timeout ? "超时" : "连不上";
}

function describeRoute(result, outlets) {
  if (!result.outlet) return "";
  const outlet = displayName(outlets.get(result.outlet), outletTitle(result.outlet));
  return [result.service, outlet, result.region && countryTitle(result.region)].filter(Boolean).join(" · ");
}
