import { html } from "../vendor/htm_preact.js";
import { elapsed } from "../lib/format.js";
import { describeOutlet } from "../lib/labels.js";
import { displayName } from "../lib/outlets.js";
import { State } from "./state_mark.js";

// 固定刻度，否则一个很慢的节点会把其他条形压得看不出差别
const fullBarDelay = 2000;

// onChoose 为空时只显示，不能点击
export function OutletCard({ outlet, badges, isCurrent, isDisabled, onChoose }) {
  const name = displayName(outlet, outlet.name);
  const history = outlet.recent_incidents > 0 ? `，最近 3 小时出过 ${outlet.recent_incidents} 次故障` : "";
  const checked = (outlet.checked_at ? `${elapsed(outlet.checked_at)}前完整检测` : "没有做过完整检测") + history;
  const content = html`
    <span class="outlet_name">${name}</span>
    ${badges.length > 0 && html`<span class="badges">${badges.map((badge) => html`<span key=${badge} class="badge">${badge}</span>`)}</span>`}
    <span class="outlet_foot">
      <${State} ...${describeOutlet(outlet)} title=${checked} />
      <span class="number">${outlet.delay_milliseconds > 0 ? `${outlet.delay_milliseconds} ms` : "—"}</span>
    </span>
    <${DelayBar} delay=${outlet.delay_milliseconds} />`;
  const className = `outlet ${isCurrent ? "outlet_current" : ""}`;
  if (!onChoose) return html`<div class=${className} title=${name}>${content}</div>`;
  return html`<button type="button" class=${className} title=${name} aria-pressed=${isCurrent} disabled=${isDisabled} onClick=${() => onChoose(outlet.name)}>${content}</button>`;
}

function DelayBar({ delay }) {
  const width = delay > 0 ? Math.min(100, Math.max(3, (delay / fullBarDelay) * 100)) : 0;
  return html`<span class="delay_track" aria-hidden="true"><span class="delay_bar" style=${{ width: `${width}%` }}></span></span>`;
}
