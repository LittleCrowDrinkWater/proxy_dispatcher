import { html } from "../vendor/htm_preact.js";

export function PageHead({ title, summary, children }) {
  return html`
    <header class="page_head">
      <div><h1>${title}</h1><p class="muted">${summary}</p></div>
      <div class="page_actions">${children}</div>
    </header>`;
}
