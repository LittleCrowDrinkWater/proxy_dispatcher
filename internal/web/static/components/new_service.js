import { html, useState } from "../vendor/htm_preact.js";
import { addService } from "../lib/api.js";
import { Dialog } from "./dialog.js";

// removed 是 config.yaml 里有、但在页面上删除过的服务
export function NewService({ removed = [], refresh, onAdded, onClose }) {
  const [name, setName] = useState("");
  const [isBusy, setIsBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const add = async (added, finish) => {
    setIsBusy(true);
    const reason = await addService(added);
    setProblem(reason);
    await refresh();
    setIsBusy(false);
    if (!reason) finish(added);
  };
  const submit = (event) => {
    event.preventDefault();
    add(name.trim(), onAdded);
  };
  const actions = html`
    <button type="submit" class="button" disabled=${isBusy || name.trim() === ""}>添加</button>
    <button type="button" class="button button_quiet" disabled=${isBusy} onClick=${onClose}>取消</button>`;
  return html`
    <${Dialog} title="添加服务" actions=${actions} onSubmit=${submit} onClose=${onClose}>
      <p class="muted">例如给视频网站单独选一批节点。先起个名称，添加之后就能指定哪些网站使用它、可以用哪些节点。</p>
      <input type="text" class="dialog_input" autofocus placeholder="名称，例如 video" aria-label="服务名称" value=${name} onInput=${(event) => setName(event.currentTarget.value)} />
      ${removed.length > 0 && html`
        <div class="removed_services">
          <span class="muted">删除过的服务，恢复后使用 config.yaml 里的设置：</span>
          ${removed.map((service) => html`<button type="button" key=${service} class="button" disabled=${isBusy} onClick=${() => add(service, onClose)}>恢复 ${service}</button>`)}
        </div>`}
      ${problem && html`<p role="alert">${problem}</p>`}
    <//>`;
}
