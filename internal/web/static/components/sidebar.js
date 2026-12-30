import { html, useState } from "../vendor/htm_preact.js";
import { elapsed, speed } from "../lib/format.js";
import { isResponsive } from "../lib/outlets.js";
import { describeOverall } from "../lib/summary.js";
import { applyTheme, currentTheme, themes } from "../lib/theme.js";
import { currentRates } from "../lib/traffic.js";
import { Icon } from "./icons.js";
import { State } from "./state_mark.js";

export function Sidebar({ pages, page, snapshot, isConnected, isRestarting, traffic }) {
  const rates = currentRates(traffic);
  const outlets = snapshot?.outlets ?? [];
  return html`
    <aside class="sidebar">
      <a class="brand" href="#/overview"><img src="icon.svg" alt="" width="28" height="28" />代理调度</a>
      <nav aria-label="页面">
        ${pages.map(([name, title]) => html`
          <a key=${name} href=${`#/${name}`} aria-current=${name === page ? "page" : undefined}>
            <${Icon} name=${name} />${title}
            ${name === "outlets" && outlets.length > 0 && html`<span class="nav_count" title="有响应的 / 全部" aria-hidden="true">${outlets.filter(isResponsive).length}/${outlets.length}</span>`}
          </a>`)}
      </nav>
      <div class="sidebar_foot">
        <dl class="rates">
          <dt><${Icon} name="download" /><span class="hidden_text">下载</span></dt><dd>${speed(rates.download)}</dd>
          <dt><${Icon} name="upload" /><span class="hidden_text">上传</span></dt><dd>${speed(rates.upload)}</dd>
        </dl>
        <div role="status"><${State} ...${describeOverall(snapshot, isConnected, isRestarting)} /></div>
        <p class="muted versions">${describeVersion(snapshot, isConnected)}</p>
        <${ThemeSwitch} />
      </div>
    </aside>`;
}

function describeVersion(snapshot, isConnected) {
  if (!isConnected || !snapshot) return "";
  return [snapshot.core_version && `内核 ${snapshot.core_version}`, `已运行 ${elapsed(snapshot.started_at)}`].filter(Boolean).join(" · ");
}

function ThemeSwitch() {
  const [selected, setSelected] = useState(currentTheme());
  const choose = (theme) => {
    applyTheme(theme);
    setSelected(theme);
  };
  return html`
    <div class="segments theme_switch" role="group" aria-label="颜色主题">
      ${themes.map(([theme, title]) => html`
        <button key=${theme} type="button" title=${title} aria-label=${title} aria-pressed=${theme === selected} onClick=${() => choose(theme)}><${Icon} name=${theme} /></button>`)}
    </div>`;
}
