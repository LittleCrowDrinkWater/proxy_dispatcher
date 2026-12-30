import { html } from "../vendor/htm_preact.js";

// Setting 是设置页的一行。original 是配置文件里的值，只在改过之后才显示。
export function Setting({ name, title, note, original, children }) {
  return html`
    <div class="setting">
      <div>
        <label for=${name}>${title}</label>
        <p class="muted" id=${`${name}_note`}>${note}</p>
        ${original !== undefined && html`<p class="muted setting_original">已经改过，config.yaml 里是「${original}」</p>`}
      </div>
      ${children}
    </div>`;
}
