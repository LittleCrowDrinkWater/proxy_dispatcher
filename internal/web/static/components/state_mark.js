import { html } from "../vendor/htm_preact.js";

// 每种状态的形状不同，不能只靠颜色区分
const shapes = {
  good: "M8 0a8 8 0 1 0 0 16A8 8 0 0 0 8 0Zm3.9 6.2-4.6 5a1 1 0 0 1-1.4 0L4 9.3l1.3-1.3 1.3 1.3 4-4.4Z",
  warning: "M8 .8 16 15H0Zm-.9 5v4.6h1.8V5.8Zm0 5.7v1.8h1.8v-1.8Z",
  serious: "M8 0l8 8-8 8-8-8Zm-.9 4v5h1.8V4Zm0 6.2V12h1.8v-1.8Z",
  critical: "M4.7 0h6.6L16 4.7v6.6L11.3 16H4.7L0 11.3V4.7Zm.7 4.1L4.1 5.4 6.7 8l-2.6 2.6 1.3 1.3L8 9.3l2.6 2.6 1.3-1.3L9.3 8l2.6-2.6-1.3-1.3L8 6.7Z",
  idle: "M8 0a8 8 0 1 0 0 16A8 8 0 0 0 8 0Zm0 2a6 6 0 1 1 0 12A6 6 0 0 1 8 2Z",
};

export function Mark({ tone }) {
  return html`<svg class=${`mark tone_${tone}`} viewBox="0 0 16 16" aria-hidden="true"><path d=${shapes[tone]} fill-rule="evenodd" /></svg>`;
}

export function State({ tone, text, title }) {
  return html`<span class="state" title=${title}><${Mark} tone=${tone} />${text}</span>`;
}
