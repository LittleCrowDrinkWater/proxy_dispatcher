import { html, useEffect, useRef, useState } from "../vendor/htm_preact.js";
import { Icon } from "./icons.js";

const feedbackDuration = 2500;

// 一段时间后自动恢复原样的状态，用于「已复制」这类短暂的反馈
function useTemporary() {
  const [value, setValue] = useState(false);
  const timer = useRef(0);
  useEffect(() => () => clearTimeout(timer.current), []);
  const show = (next) => {
    clearTimeout(timer.current);
    setValue(next);
    if (next) timer.current = setTimeout(() => setValue(false), feedbackDuration);
  };
  return [value, show];
}

export function CopyButton({ text, label = "复制" }) {
  const [feedback, showFeedback] = useTemporary();
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      showFeedback("已复制");
    } catch {
      showFeedback("复制失败，请手动选中");
    }
  };
  return html`
    <button type="button" class="button" onClick=${copy}>
      <${Icon} name=${feedback === "已复制" ? "done" : "copy"} /><span aria-live="polite">${feedback || label}</span>
    </button>`;
}

// 影响较大的操作要点两次，避免误触
export function ConfirmButton({ label, confirmLabel, onConfirm, isDisabled }) {
  const [isArmed, setIsArmed] = useTemporary();
  const click = () => {
    setIsArmed(!isArmed);
    if (isArmed) onConfirm();
  };
  return html`<button type="button" class=${`button ${isArmed ? "button_danger" : ""}`} disabled=${isDisabled} onClick=${click}>${isArmed ? confirmLabel : label}</button>`;
}

// 一组互斥的选项，options 的每一项是值和名称
export function Segments({ label, options, value, onChange }) {
  return html`
    <div class="segments" role="group" aria-label=${label}>
      ${options.map(([option, title]) => html`
        <button key=${option} type="button" aria-pressed=${option === value} onClick=${() => onChange(option)}>${title}</button>`)}
    </div>`;
}
