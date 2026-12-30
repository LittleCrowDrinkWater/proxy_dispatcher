import { html, useState } from "../vendor/htm_preact.js";
import { changeSource, deleteSource } from "../lib/api.js";
import { ConfirmButton } from "./buttons.js";
import { Dialog } from "./dialog.js";
import { SourceValue } from "./source_value.js";

export function SourceSettings({ source, refresh, onClose }) {
  const [value, setValue] = useState("");
  const [isBusy, setIsBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const run = async (action) => {
    setIsBusy(true);
    setProblem("");
    const reason = await action();
    setProblem(reason);
    await refresh();
    setIsBusy(false);
    if (!reason) onClose();
  };
  const submit = (event) => {
    event.preventDefault();
    return run(() => changeSource(source.name, value));
  };
  const actions = html`
    <button type="submit" class="button" disabled=${isBusy || value.trim() === ""}>${isBusy ? "正在处理…" : "保存"}</button>
    <button type="button" class="button button_quiet" disabled=${isBusy} onClick=${onClose}>取消</button>
    <div class="dialog_extra"><${ConfirmButton} label="删除来源" confirmLabel="再点一次删除" isDisabled=${isBusy} onConfirm=${() => run(() => deleteSource(source.name))} /></div>
    ${problem && html`<p role="alert">${problem}</p>`}`;
  return html`
    <${Dialog} title=${`编辑 ${source.name}`} actions=${actions} onSubmit=${submit} onClose=${onClose}>
      <div class="form_fields">
        <p class="muted">填写新的内容会换掉原来的，各个服务对它的设置都保留。原来的内容等同于密码，所以不在这里显示。</p>
        <${SourceValue} kind=${source.kind} value=${value} isDisabled=${isBusy} onInput=${setValue} />
      </div>
    <//>`;
}
