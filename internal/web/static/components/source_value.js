import { html } from "../vendor/htm_preact.js";
import { sourceKinds } from "../lib/sources.js";

// 订阅地址、节点链接、路径或端口，按种类显示不同的输入框
export function SourceValue({ kind, value, isDisabled, onInput }) {
  const { title, placeholder, hint, isLong } = sourceKinds[kind];
  const input = (event) => onInput(event.currentTarget.value);
  const attributes = { value, placeholder, disabled: isDisabled, spellcheck: false, autocomplete: "off", autofocus: true, onInput: input };
  return html`
    <label><span>${title}</span>
      ${isLong ? html`<textarea rows="5" ...${attributes}></textarea>` : html`<input type="text" ...${attributes} />`}
      <span class="muted">${hint}</span></label>`;
}
