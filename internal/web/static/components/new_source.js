import { html, useState } from "../vendor/htm_preact.js";
import { addSource } from "../lib/api.js";
import { sourceKinds, suggestName } from "../lib/sources.js";
import { Dialog } from "./dialog.js";
import { SourceValue } from "./source_value.js";

export function NewSource({ snapshot, refresh, onClose }) {
  const [kind, setKind] = useState("address");
  const [name, setName] = useState(null);
  const [value, setValue] = useState("");
  const [chosen, setChosen] = useState(() => new Set(snapshot.services.filter((service) => service.is_default).map((service) => service.name)));
  const [isBusy, setIsBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const effectiveName = (name ?? suggestName(kind, snapshot.sources ?? [])).trim();
  const toggle = (service) => setChosen((former) => {
    const next = new Set(former);
    if (!next.delete(service)) next.add(service);
    return next;
  });
  const submit = async (event) => {
    event.preventDefault();
    setIsBusy(true);
    setProblem("");
    const reason = await addSource(effectiveName, { kind, value, services: [...chosen] });
    setProblem(reason);
    await refresh();
    setIsBusy(false);
    if (!reason) onClose();
  };
  const actions = html`
    <button type="submit" class="button" disabled=${isBusy || value.trim() === "" || effectiveName === ""}>${isBusy ? "正在检查…" : "添加"}</button>
    <button type="button" class="button button_quiet" disabled=${isBusy} onClick=${onClose}>取消</button>
    ${problem && html`<p role="alert">${problem}</p>`}`;
  return html`
    <${Dialog} title="添加来源" actions=${actions} onSubmit=${submit} onClose=${onClose}>
      <div class="form_fields">
        <label><span>种类</span>
          <select value=${kind} disabled=${isBusy} onChange=${(event) => setKind(event.currentTarget.value)}>
            ${Object.entries(sourceKinds).map(([option, { title }]) => html`<option key=${option} value=${option}>${title}</option>`)}
          </select></label>
        <${SourceValue} kind=${kind} value=${value} isDisabled=${isBusy} onInput=${setValue} />
        <label><span>名称</span><input type="text" value=${name ?? effectiveName} disabled=${isBusy} onInput=${(event) => setName(event.currentTarget.value)} /></label>
        <fieldset disabled=${isBusy}>
          <legend>哪些服务可以自动选择它</legend>
          ${snapshot.services.map((service) => html`
            <label key=${service.name}><input type="checkbox" checked=${chosen.has(service.name)} onChange=${() => toggle(service.name)} />${service.name}</label>`)}
          <p class="muted">新的来源排在最后，前面的都不能用时才会换到它。以后可以在每个服务的「编辑」里按地区调整。</p>
        </fieldset>
      </div>
    <//>`;
}
