import { html } from "../vendor/htm_preact.js";
import { elapsed } from "../lib/format.js";
import { describeOutlet } from "../lib/labels.js";
import { displayName } from "../lib/outlets.js";
import { OutletSpeed } from "./outlet_speed.js";
import { State } from "./state_mark.js";

// 固定刻度，否则一个很慢的节点会把其他条形压得看不出差别
const fullBarDelay = 2000;

// onChoose 为空时只显示，不能点击
export function OutletCard({ outlet, speed, badges, isCurrent, isDisabled, onChoose, refresh }) {
  const name = displayName(outlet, outlet.name);
  const history = outlet.recent_incidents > 0 ? `，最近 3 小时出过 ${outlet.recent_incidents} 次故障` : "";
  const checked = (outlet.checked_at ? `${elapsed(outlet.checked_at)}前完整检测` : "没有做过完整检测") + history;
  return html`
    <div class=${`outlet ${isCurrent ? "outlet_current" : ""}`} title=${`${name}\n${checked}`}>
      ${onChoose
        ? html`<button type="button" class="outlet_name outlet_choose" aria-pressed=${isCurrent} disabled=${isDisabled} onClick=${() => onChoose(outlet.name)}>${name}</button>`
        : html`<span class="outlet_name">${name}</span>`}
      ${badges.length > 0 && html`<span class="badges">${badges.map((badge) => html`<span key=${badge} class="badge">${badge}</span>`)}</span>`}
      <span class="outlet_foot">
        <${State} ...${describeOutlet(outlet)} />
        <span class="number">${outlet.delay_milliseconds > 0 ? `${outlet.delay_milliseconds} ms` : "—"}</span>
      </span>
      <${DelayBar} delay=${outlet.delay_milliseconds} />
      <${OutletSpeed} name=${outlet.name} label=${name} speed=${speed} refresh=${refresh} />
    </div>`;
}

function DelayBar({ delay }) {
  const width = delay > 0 ? Math.min(100, Math.max(3, (delay / fullBarDelay) * 100)) : 0;
  return html`<span class="delay_track" aria-hidden="true"><span class="delay_bar" style=${{ width: `${width}%` }}></span></span>`;
}
