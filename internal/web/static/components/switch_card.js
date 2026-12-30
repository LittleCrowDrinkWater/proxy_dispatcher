import { html, useState } from "../vendor/htm_preact.js";
import { State } from "./state_mark.js";

// SwitchCard 是带开关的卡片。describe 得到是否正在切换，返回要显示的文字；apply 返回失败的原因，成功时为空。
export function SwitchCard({ name, title, isOn, isLocked, describe, apply, refresh, extra }) {
  const [requested, setRequested] = useState(null);
  const [problem, setProblem] = useState("");
  const { tone, text, note } = describe(requested !== null);
  const isDisabled = requested !== null || isLocked;
  const change = async (isWanted) => {
    setRequested(isWanted);
    setProblem("");
    setProblem(await apply(isWanted));
    await refresh();
    setRequested(null);
  };
  return html`
    <section class="card switch_card" aria-labelledby=${`${name}_title`}>
      <div>
        <h2 id=${`${name}_title`}>${title}</h2>
        <p role="status"><${State} tone=${tone} text=${text} /></p>
        <p class="muted" id=${`${name}_note`}>${note}</p>
        ${problem && html`<p role="alert">${problem}</p>`}
      </div>
      <div class="switch_actions">
        ${extra?.(change, isDisabled)}
        <button type="button" role="switch" class="switch" aria-checked=${requested ?? isOn} aria-labelledby=${`${name}_title`} aria-describedby=${`${name}_note`} disabled=${isDisabled} onClick=${() => change(!isOn)}></button>
      </div>
    </section>`;
}
