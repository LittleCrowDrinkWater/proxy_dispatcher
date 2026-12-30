import { html } from "../vendor/htm_preact.js";

// options 的每一项是值和名称
export function UseSelect({ label, options, value, isDisabled, onChange }) {
  return html`
    <select aria-label=${label} value=${value} disabled=${isDisabled} onChange=${(event) => onChange(event.currentTarget.value)}>
      ${options.map(([option, title]) => html`<option key=${option} value=${option} disabled=${option === undefined}>${title}</option>`)}
    </select>`;
}
