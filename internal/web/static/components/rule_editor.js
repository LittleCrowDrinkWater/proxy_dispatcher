import { html, useState } from "../vendor/htm_preact.js";
import { deletePageRule, deletePageRules, savePageRule } from "../lib/api.js";
import { decodeTarget, encodeTarget, kinds, ruleProblems, sortRules } from "../lib/page_rules.js";
import { ConfirmButton } from "./buttons.js";
import { Icon } from "./icons.js";
import { NewRule } from "./new_rule.js";
import { TargetSelect } from "./target_select.js";

export function RuleEditor({ rules, services, refresh }) {
  const [isBusy, setIsBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const apply = async (action) => {
    setIsBusy(true);
    const reason = await action();
    setProblem(reason);
    await refresh();
    setIsBusy(false);
    return reason === "";
  };
  return html`
    <section class="card" aria-labelledby="page_rules_title">
      <div class="card_head">
        <h2 id="page_rules_title">我添加的规则</h2>
        ${rules.length > 0 && html`<${ConfirmButton} label="全部删除" confirmLabel="再点一次，只留下 config.yaml 里的" isDisabled=${isBusy} onConfirm=${() => apply(deletePageRules)} />`}
      </div>
      <p class="muted">优先于 config.yaml 里的规则。保存后马上对新的连接生效，已经打开的连接不受影响，重新打开网页或程序后才会改变。</p>
      <${NewRule} services=${services} isBusy=${isBusy} onSave=${(rule) => apply(() => savePageRule(rule))} />
      ${problem && html`<p role="alert">${problem}</p>`}
      ${rules.length > 0 && html`
        <table class="page_rules">
          <thead><tr><th scope="col">哪些流量</th><th scope="col">走哪里</th><th scope="col"><span class="hidden_text">操作</span></th></tr></thead>
          <tbody>
            ${sortRules(rules).map((rule) => html`
              <tr key=${`${rule.kind} ${rule.value}`}>
                <td><span class="main_line">${rule.value}</span><span class="muted">${kinds[rule.kind]?.title ?? rule.kind}${rule.problem && ` · 没有生效：${ruleProblems[rule.problem] ?? rule.problem}`}</span></td>
                <td><${TargetSelect} label=${`${rule.value} 走哪里`} services=${services} value=${encodeTarget(rule)} isDisabled=${isBusy} onChange=${(target) => apply(() => savePageRule({ kind: rule.kind, value: rule.value, ...decodeTarget(target) }))} /></td>
                <td><button type="button" class="button button_quiet button_icon" title="删除" aria-label=${`删除 ${rule.value}`} disabled=${isBusy} onClick=${() => apply(() => deletePageRule(rule))}><${Icon} name="close" /></button></td>
              </tr>`)}
          </tbody>
        </table>`}
    </section>`;
}
