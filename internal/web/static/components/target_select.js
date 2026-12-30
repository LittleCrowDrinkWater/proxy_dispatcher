import { html } from "../vendor/htm_preact.js";
import { decodeTarget, targetOptions } from "../lib/page_rules.js";

// 规则可以指向的服务，加上直连和屏蔽。value 为空时还没有选，不替用户预选：选错会把无关的网站送去 Claude 的出口
export function TargetSelect({ label, services, value, isDisabled, onChange }) {
  const options = targetOptions(services);
  const isMissing = value !== "" && !options.some(([option]) => option === value);
  return html`
    <select aria-label=${label} value=${value} disabled=${isDisabled} onChange=${(event) => onChange(event.currentTarget.value)}>
      ${value === "" && html`<option value="" disabled>请选择</option>`}
      ${isMissing && html`<option value=${value}>${decodeTarget(value).service}（已不存在）</option>`}
      ${options.map(([option, title]) => html`<option key=${option} value=${option}>${title}</option>`)}
    </select>`;
}
