import { html, useState } from "../vendor/htm_preact.js";
import { savePageRule } from "../lib/api.js";
import { decodeTarget, describeSuggestion, suggestRules } from "../lib/page_rules.js";
import { Dialog } from "./dialog.js";
import { TargetSelect } from "./target_select.js";

// 为一条连接设置以后走哪里
export function RuleDialog({ connection, services, onClose }) {
  const suggestions = suggestRules(connection);
  const [index, setIndex] = useState(0);
  const [target, setTarget] = useState("");
  const [isBusy, setIsBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const submit = async (event) => {
    event.preventDefault();
    setIsBusy(true);
    const reason = await savePageRule({ ...suggestions[index], ...decodeTarget(target) });
    setIsBusy(false);
    setProblem(reason);
    if (!reason) onClose();
  };
  const actions = html`
    <button type="submit" class="button" disabled=${isBusy || target === ""}>保存</button>
    <button type="button" class="button button_quiet" onClick=${onClose}>取消</button>`;
  return html`
    <${Dialog} title="以后走哪里" actions=${actions} onSubmit=${submit} onClose=${onClose}>
      <fieldset>
        <legend class="muted">哪些流量</legend>
        ${suggestions.map((suggestion, position) => html`
          <label key=${`${suggestion.kind} ${suggestion.value}`}><input type="radio" name="traffic" autofocus=${position === 0} checked=${position === index} onChange=${() => setIndex(position)} />${describeSuggestion(suggestion)}</label>`)}
      </fieldset>
      <label class="dialog_target"><span class="muted">走</span><${TargetSelect} label="走哪里" services=${services} value=${target} onChange=${setTarget} /></label>
      <p class="muted">只对新的连接生效，这条连接不变。可以在规则页修改或删除。</p>
      ${problem && html`<p role="alert">${problem}</p>`}
    <//>`;
}
