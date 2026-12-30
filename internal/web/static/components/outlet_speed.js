import { html, useState } from "../vendor/htm_preact.js";
import { measureSpeed } from "../lib/api.js";
import { describeSpeed } from "../lib/outlets.js";

// 显示手动测得的网速和测量按钮。name 是出口的完整名称，label 用来区分页面上的多个按钮
export function OutletSpeed({ name, label, speed, refresh }) {
  const [isBusy, setIsBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const measure = async () => {
    setIsBusy(true);
    setProblem("");
    const reason = await measureSpeed(name);
    setProblem(reason);
    await refresh();
    setIsBusy(false);
  };
  return html`
    <span class="outlet_speed">
      ${problem ? html`<span role="alert">${problem}</span>` : html`<span>${describeSpeed(speed)}</span>`}
      <button type="button" class="link_button" title="下载约 5 MB，会用掉代理的流量" aria-label=${`测 ${label} 的网速`} disabled=${isBusy} onClick=${measure}>${isBusy ? "正在测…" : "测网速"}</button>
    </span>`;
}
