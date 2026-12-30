import { html, useState } from "../vendor/htm_preact.js";
import { adjustService, releaseOutlet } from "../lib/api.js";
import { elapsed, speed } from "../lib/format.js";
import { describeOutlet, policies, sensitivities, sourceTitle } from "../lib/labels.js";
import { displayName } from "../lib/outlets.js";
import { describeTraffic } from "../lib/page_rules.js";
import { OutletSpeed } from "./outlet_speed.js";
import { State } from "./state_mark.js";
import { UseSelect } from "./use_select.js";

export function ServiceCard({ service, rules, outlets, snapshot, usage, refresh, onSwitch, onEdit }) {
  const [problem, setProblem] = useState("");
  const [isBusy, setIsBusy] = useState(false);
  const current = outlets.get(service.current);
  const standbys = (service.standbys ?? []).map((name) => displayName(outlets.get(name), name));
  const act = async (action) => {
    setIsBusy(true);
    setProblem(await action());
    await refresh();
    setIsBusy(false);
  };
  return html`
    <article class="card service">
      <div class="card_head"><h3>${service.name}</h3><${State} ...${describeService(service, current, snapshot)} /></div>
      <p class="service_outlet">${service.current ? displayName(current, service.current) : "没有出口"}</p>
      <p class="muted">${describeUsage(service, current, usage)}</p>
      ${current && html`<p class="muted"><${OutletSpeed} key=${current.name} name=${current.name} label=${`${service.name} 正在使用的出口`} speed=${snapshot.speeds?.[current.name]} refresh=${refresh} /></p>`}
      <dl class="details">
        <dt>适用于</dt><dd>${describeTraffic(service, rules)}</dd>
        <dt>切换方式</dt><dd>
          <${UseSelect} label=${`${service.name} 的切换方式`} options=${Object.entries(policies)} value=${service.policy} isDisabled=${isBusy} onChange=${(policy) => act(() => adjustService(service.name, { policy }))} />
          ${service.is_pinned && html`<span class="muted">现在手动固定，失效或恢复自动后才按这个切换</span>`}
        </dd>
        <dt>灵敏度</dt><dd><${UseSelect} label=${`${service.name} 的灵敏度`} options=${Object.entries(sensitivities)} value=${service.sensitivity} isDisabled=${isBusy} onChange=${(sensitivity) => act(() => adjustService(service.name, { sensitivity }))} /></dd>
        <dt>备用</dt><dd>${standbys.join("、") || "暂无"}</dd>
      </dl>
      <div class="card_actions">
        <button type="button" class="button" aria-haspopup="dialog" aria-label=${`切换 ${service.name} 的出口`} onClick=${onSwitch}>切换出口</button>
        <button type="button" class="button" aria-haspopup="dialog" aria-label=${`编辑 ${service.name}`} onClick=${onEdit}>编辑</button>
        ${service.is_pinned && html`<button type="button" class="button" disabled=${isBusy} onClick=${() => act(() => releaseOutlet(service.name))}>恢复自动</button>`}
        ${problem && html`<span role="alert">${problem}</span>`}
      </div>
    </article>`;
}

function describeService(service, current, snapshot) {
  // 断网期间不检测，出口里留着的是断网之前的结果
  if (current && snapshot.is_offline) return { tone: "idle", text: "断网，暂停检测" };
  if (current) return describeOutlet(current);
  if (snapshot.phase !== "running") return { tone: "idle", text: "正在挑选出口" };
  return { tone: "critical", text: "正在拒绝请求" };
}

function describeUsage(service, current, usage) {
  const parts = [];
  if (current && current.source !== current.label && current.source !== "direct") parts.push(`来自 ${sourceTitle(current.source)}`);
  if (current?.delay_milliseconds > 0) parts.push(`延迟 ${current.delay_milliseconds} ms`);
  if (current && service.switched_at) parts.push(`已使用 ${elapsed(service.switched_at)}`);
  parts.push(usage ? `${usage.count} 个连接，下载 ${speed(usage.download)}` : "没有连接");
  return parts.join(" · ");
}
