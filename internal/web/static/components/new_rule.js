import { html, useState } from "../vendor/htm_preact.js";
import { decodeTarget, encodeTarget, kinds } from "../lib/page_rules.js";
import { TargetSelect } from "./target_select.js";

// service 不为空时，规则固定指向这个服务，不用再选走哪里
export function NewRule({ services, service, isBusy, onSave }) {
  const [kind, setKind] = useState("site");
  const [value, setValue] = useState("");
  const [chosen, setChosen] = useState("");
  const target = service ? encodeTarget({ action: "service", service }) : chosen;
  const submit = async (event) => {
    event.preventDefault();
    if (await onSave({ kind, value, ...decodeTarget(target) })) setValue("");
  };
  return html`
    <form class="rule_form" onSubmit=${submit}>
      <select aria-label="按什么分流" value=${kind} onChange=${(event) => setKind(event.currentTarget.value)}>
        ${Object.entries(kinds).map(([name, { title }]) => html`<option key=${name} value=${name}>${title}</option>`)}
      </select>
      <input type="text" placeholder=${kinds[kind].placeholder} aria-label=${kinds[kind].title} value=${value} onInput=${(event) => setValue(event.currentTarget.value)} />
      ${!service && html`<span class="muted">走</span><${TargetSelect} label="走哪里" services=${services} value=${chosen} onChange=${setChosen} />`}
      <button type="submit" class="button" disabled=${isBusy || value.trim() === "" || target === ""}>添加</button>
    </form>
    <p class="muted">${kinds[kind].hint}</p>`;
}
