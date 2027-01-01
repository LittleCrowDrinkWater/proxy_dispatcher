import { html, useState } from "../vendor/htm_preact.js";
import { setSourceOrder, updateSource } from "../lib/api.js";
import { compareOutlets, indexUsers } from "../lib/outlets.js";
import { canUpdate, describeOrder, describeSource, describeSubscription, kindName, moved } from "../lib/sources.js";
import { Icon } from "./icons.js";
import { NewSource } from "./new_source.js";
import { OutletCard } from "./outlet_card.js";
import { SourceSettings } from "./source_settings.js";

export function Sources({ snapshot, refresh }) {
  // 正在进行的操作：更新时是来源的名称
  const [busyWith, setBusyWith] = useState("");
  const [problem, setProblem] = useState("");
  // 正在显示的弹框，以及它针对的来源
  const [opened, setOpened] = useState({ dialog: "", source: "" });
  const sources = snapshot?.sources ?? [];
  if (!snapshot || snapshot.phase === "starting") return null;
  const names = sources.map(({ name }) => name);
  const users = indexUsers(snapshot);
  const bySource = Map.groupBy(snapshot.outlets ?? [], (outlet) => outlet.source);
  const isBusy = busyWith !== "";
  const run = async (subject, action) => {
    setBusyWith(subject);
    setProblem("");
    const reason = await action();
    setProblem(reason && subject !== "order" ? `${subject}：${reason}` : reason);
    await refresh();
    setBusyWith("");
  };
  const apply = (order) => run("order", () => setSourceOrder(order));
  const close = () => setOpened({ dialog: "", source: "" });
  const edited = opened.dialog === "edit" && sources.find(({ name }) => name === opened.source);
  const hasButtons = sources.some((source) => canUpdate(source) || source.is_added);
  return html`
    <section class="card" aria-labelledby="sources_title">
      <div class="card_head">
        <h2 id="sources_title">来源</h2>
        <div class="head_actions">
          ${snapshot.is_source_order_custom && html`<button type="button" class="button button_quiet" disabled=${isBusy} onClick=${() => apply([])}>恢复配置里的顺序</button>`}
          ${names.length > 0 && html`<button type="button" class="button" aria-haspopup="dialog" onClick=${() => setOpened({ dialog: "new", source: "" })}>添加来源</button>`}
        </div>
      </div>
      ${names.length > 1 && html`<p class="muted" role="status">${describeOrder(snapshot)}</p>`}
      ${problem && html`<p role="alert">${problem}</p>`}
      ${names.length === 0 && html`
        <p>还没有来源。粘贴机场的订阅地址或节点链接，或者填电脑上其他代理软件的端口，添加之后代理才能使用。</p>
        <div class="card_actions"><button type="button" class="button button_main" aria-haspopup="dialog" onClick=${() => setOpened({ dialog: "new", source: "" })}>添加第一个来源</button></div>
        <p class="muted">在另一台电脑上用过的话，可以在那边的设置页导出，再到<a href="#/settings">这里的设置页</a>导入。</p>`}
      ${names.length > 0 && html`<ol class=${`sources ${hasButtons ? "sources_managed" : ""}`}>
        ${sources.map((source, index) => html`
          <li key=${source.name}>
            <${SourceDetails} source=${source} outlets=${bySource.get(source.name) ?? []} users=${users} speeds=${snapshot.speeds} refresh=${refresh} />
            <div class="source_actions">
              ${canUpdate(source) && html`<button type="button" class="button" aria-label=${`更新 ${source.name}`} disabled=${isBusy} onClick=${() => run(source.name, () => updateSource(source.name))}>${busyWith === source.name ? "更新中…" : "更新"}</button>`}
              ${source.is_added && html`<button type="button" class="button" aria-haspopup="dialog" aria-label=${`编辑 ${source.name}`} disabled=${isBusy} onClick=${() => setOpened({ dialog: "edit", source: source.name })}>编辑</button>`}
              ${names.length > 1 && html`
                <button type="button" class="button button_icon" title="提高优先级" aria-label=${`提高 ${source.name} 的优先级`} disabled=${isBusy || index === 0} onClick=${() => apply(moved(names, source.name, -1))}><${Icon} name="upload" /></button>
                <button type="button" class="button button_icon" title="降低优先级" aria-label=${`降低 ${source.name} 的优先级`} disabled=${isBusy || index === names.length - 1} onClick=${() => apply(moved(names, source.name, 1))}><${Icon} name="download" /></button>`}
            </div>
          </li>`)}
      </ol>`}
      ${opened.dialog === "new" && html`<${NewSource} snapshot=${snapshot} refresh=${refresh} onClose=${close} />`}
      ${edited && html`<${SourceSettings} key=${edited.name} source=${edited} refresh=${refresh} onClose=${close} />`}
    </section>`;
}

// 来源可能有几百个节点，展开后才生成里面的内容
function SourceDetails({ source, outlets, users, speeds, refresh }) {
  const [isOpen, setIsOpen] = useState(false);
  const subscription = describeSubscription(source);
  return html`
    <details class="source" onToggle=${(event) => setIsOpen(event.currentTarget.open)}>
      <summary><span class="source_name">${source.name}</span> <span class="badge">${kindName(source.kind)}</span> <span class="muted">${describeSource(outlets, users)}</span>
        ${subscription && html`<span class="source_subscription muted">${subscription}</span>`}</summary>
      ${isOpen && html`
        ${!source.is_added && html`<p class="muted">写在 config.yaml 里，要修改或删除请编辑那个文件。</p>`}
        <div class="outlets">
          ${[...outlets].sort(compareOutlets(users)).map((outlet) => html`
            <${OutletCard} key=${outlet.name} outlet=${outlet} speed=${speeds?.[outlet.name]} refresh=${refresh} badges=${(users.get(outlet.name) ?? []).map((name) => `${name} 正在使用`)} isCurrent=${users.has(outlet.name)} />`)}
        </div>`}
    </details>`;
}
