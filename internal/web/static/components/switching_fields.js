import { html } from "../vendor/htm_preact.js";
import { policies, policyNotes, sensitivities, sensitivityNotes } from "../lib/labels.js";
import { Segments } from "./buttons.js";

// 按什么挑选出口，以及有多大的问题才换
export function SwitchingFields({ policy, sensitivity, isDisabled, onPolicy, onSensitivity }) {
  return html`
    <fieldset disabled=${isDisabled}>
      <legend>切换方式</legend>
      ${Object.entries(policies).map(([option, title]) => html`
        <label key=${option}><input type="radio" name="policy" checked=${policy === option} onChange=${() => onPolicy(option)} /><span>${title}<span class="muted">${policyNotes[option]}</span></span></label>`)}
    </fieldset>
    <fieldset disabled=${isDisabled}>
      <legend>灵敏度</legend>
      <div class="sensitivity">
        <${Segments} label="档位" options=${Object.entries(sensitivities)} value=${sensitivity} onChange=${onSensitivity} />
        <span class="muted">${sensitivityNotes[sensitivity]}</span>
      </div>
    </fieldset>`;
}
