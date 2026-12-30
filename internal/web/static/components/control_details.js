import { html } from "../vendor/htm_preact.js";

export function ControlDetails({ control }) {
  const hosts = (sites) => (sites ?? []).map((site) => new URL(site).hostname).join("、") || "无";
  return html`
    <details class="card control">
      <summary>直连对照</summary>
      <p class="muted">每个出口都和不走代理的直连比较，用来识别「看着正常、其实没走代理」的情况。</p>
      <dl class="details">
        <dt>可靠性</dt><dd>${control?.is_usable ? "可以用来对照" : "暂时不能用来对照，出口要能打开全部检测网站才算正常"}</dd>
        <dt>直连能打开</dt><dd>${hosts(control?.opened_sites)}</dd>
        <dt>直连打不开</dt><dd>${hosts(control?.blocked_sites)}</dd>
        <dt>直连出口地址</dt><dd>${control?.exit_address || "未知"}</dd>
      </dl>
    </details>`;
}
