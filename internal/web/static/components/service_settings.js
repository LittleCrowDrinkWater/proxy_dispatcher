import { html, useState } from "../vendor/htm_preact.js";
import { changeService, deleteService, renameService } from "../lib/api.js";
import { useData } from "../lib/polling.js";
import { rulesOf } from "../lib/page_rules.js";
import { changeOf, countUses, deletionLabel, directUses, renameProblem, serviceProblems } from "../lib/service_scope.js";
import { ConfirmButton } from "./buttons.js";
import { Dialog } from "./dialog.js";
import { ScopeTable } from "./scope_table.js";
import { ServiceTraffic } from "./service_traffic.js";
import { SwitchingFields } from "./switching_fields.js";
import { UseSelect } from "./use_select.js";

// 除了适用的流量，改动先留在页面上，保存后才一起生效，否则每点一下都可能换出口
export function ServiceSettings({ name, snapshot, refresh, onClose, onRename, onDelete }) {
  const { data } = useData("api/service_settings", 3000);
  const { data: rules, refresh: refreshRules } = useData("api/page_rules", 3000);
  const [draft, setDraft] = useState({});
  const [isBusy, setIsBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [isLeaving, setIsLeaving] = useState(false);
  const settings = data?.find((service) => service.name === name);
  const service = snapshot.services.find((candidate) => candidate.name === name);
  if (!settings || !service) return html`<${Dialog} title=${`编辑 ${name}`} isWide onClose=${onClose}><p class="empty">正在读取…</p><//>`;

  const scope = draft.scope ?? settings.scope;
  const hasChanged = Boolean(draft.policy || draft.sensitivity || draft.scope);
  const nodes = (snapshot.outlets ?? []).filter(({ source }) => source !== "direct");
  const counts = countUses(scope, nodes, settings.unsupported_regions);
  const isCustom = settings.is_policy_custom || settings.sensitivity !== "standard" || settings.is_scope_custom;
  const ruleCount = rulesOf(name, rules).length;
  const renamed = (draft.name ?? name).trim();
  const isUnsaved = hasChanged || renamed !== name;
  const change = (part) => {
    setIsLeaving(false);
    setDraft({ ...draft, ...part });
  };
  // 按 Esc 或点到弹框外面可能是误触，有改动时先提醒
  const leave = () => (isUnsaved ? setIsLeaving(true) : onClose());
  const run = async (action, finish) => {
    setIsBusy(true);
    const reason = await action();
    setProblem(reason);
    await refresh();
    setIsBusy(false);
    if (!reason) finish();
  };
  const save = () => run(async () => {
    const reason = renameProblem(name, renamed, snapshot.services) || (hasChanged ? await changeService(name, changeOf(settings, draft)) : "");
    return reason || renamed === name ? reason : renameService(name, renamed);
  }, () => (renamed === name ? onClose() : onRename(renamed)));
  const actions = html`
    <button type="button" class="button" disabled=${isBusy || !isUnsaved} onClick=${save}>保存</button>
    <button type="button" class="button button_quiet" disabled=${isBusy} onClick=${onClose}>${isUnsaved ? "不保存" : "关闭"}</button>
    <div class="dialog_extra">
      ${isCustom && html`<button type="button" class="button button_quiet" disabled=${isBusy} onClick=${() => run(() => changeService(name, {}), onClose)}>${settings.is_added ? "恢复成和默认服务一样" : "恢复 config.yaml 里的"}</button>`}
      ${settings.deletion_problem ? html`<span class="muted">${serviceProblems[settings.deletion_problem]}</span>` : html`<${ConfirmButton} label="删除服务" confirmLabel=${deletionLabel(settings, ruleCount)} isDisabled=${isBusy} onConfirm=${() => run(() => deleteService(name), onDelete)} />`}
    </div>
    ${problem && html`<p role="alert">${problem}</p>`}
    ${isLeaving && isUnsaved && html`<p role="alert">有改动还没有保存，请选择「保存」或「不保存」。</p>`}`;
  return html`
    <${Dialog} title=${`编辑 ${name}`} isWide actions=${actions} onClose=${leave}>
      <div class="service_settings">
        ${settings.is_added && html`
          <label class="service_name"><span>名称</span><input type="text" value=${draft.name ?? name} disabled=${isBusy} onInput=${(event) => change({ name: event.currentTarget.value })} />
            ${renamed !== name && html`<span class="muted">改名后，正在使用它的连接会断开重连。</span>`}</label>`}
        <${ServiceTraffic} service=${service} rules=${rules} refresh=${() => Promise.all([refreshRules(), refresh()])} />
        <${SwitchingFields} policy=${draft.policy ?? settings.policy} sensitivity=${draft.sensitivity ?? settings.sensitivity} isDisabled=${isBusy}
          onPolicy=${(policy) => change({ policy })} onSensitivity=${(sensitivity) => change({ sensitivity })} />
        <div class="direct_use">
          <h3>直连</h3>
          <${UseSelect} label="直连" options=${Object.entries(directUses)} value=${scope.direct} isDisabled=${isBusy} onChange=${(direct) => change({ scope: { ...scope, direct } })} />
          <span class="muted">${settings.unsupported_regions ? "使用之前会检查所在地区，Claude 不支持时自动跳过。" : "不经过代理，网站会看到你自己的地址。"}</span>
        </div>
        <h3>可以使用的节点</h3>
        <p class="muted">自动选择 ${counts.automatic} 个，仅手动 ${counts.manual} 个，不用 ${counts.never} 个。点地区名称可以单独设置里面的节点。正在使用的被排除时马上换走，否则不换。</p>
        <${ScopeTable} scope=${scope} sources=${snapshot.sources ?? []} outlets=${nodes} unsupportedRegions=${settings.unsupported_regions} isDisabled=${isBusy} onChange=${(changed) => change({ scope: changed })} />
      </div>
    <//>`;
}
