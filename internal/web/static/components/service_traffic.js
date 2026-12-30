import { html, useState } from "../vendor/htm_preact.js";
import { deletePageRule, savePageRule } from "../lib/api.js";
import { kinds, ruleProblems, rulesOf } from "../lib/page_rules.js";
import { Icon } from "./icons.js";
import { NewRule } from "./new_rule.js";

// 哪些流量使用这个服务。这里改的就是规则页上的规则，所以和规则页一样马上生效
export function ServiceTraffic({ service, rules, refresh }) {
  const [isBusy, setIsBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const own = rulesOf(service.name, rules);
  const configured = [...(service.domains ?? []), ...(service.is_default ? ["其他所有国外网站"] : [])];
  const apply = async (action) => {
    setIsBusy(true);
    const reason = await action();
    setProblem(reason);
    await refresh();
    setIsBusy(false);
    return reason === "";
  };
  return html`
    <h3>哪些流量使用它</h3>
    <p class="muted">添加和删除马上生效，不用点「保存」。已经指定给别的服务的，会改为走这里。</p>
    ${configured.length > 0 && html`<p class="traffic_configured">${configured.join("、")}<span class="muted">写在 config.yaml 里</span></p>`}
    ${configured.length + own.length === 0 && html`<p class="traffic_configured">还没有指定，现在没有流量使用它。</p>`}
    ${own.length > 0 && html`
      <ul class="traffic">
        ${own.map((rule) => html`
          <li key=${`${rule.kind} ${rule.value}`}>
            <span>${rule.value}<span class="muted">${kinds[rule.kind]?.title ?? rule.kind}${rule.problem && ` · 没有生效：${ruleProblems[rule.problem] ?? rule.problem}`}</span></span>
            <button type="button" class="button button_quiet button_icon" title="删除" aria-label=${`删除 ${rule.value}`} disabled=${isBusy} onClick=${() => apply(() => deletePageRule(rule))}><${Icon} name="close" /></button>
          </li>`)}
      </ul>`}
    <${NewRule} service=${service.name} isBusy=${isBusy} onSave=${(rule) => apply(() => savePageRule(rule))} />
    ${problem && html`<p role="alert">${problem}</p>`}`;
}
