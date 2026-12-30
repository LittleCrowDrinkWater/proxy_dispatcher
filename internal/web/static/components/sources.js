import { html, useState } from "../vendor/htm_preact.js";
import { setSourceOrder } from "../lib/api.js";
import { compareOutlets, indexUsers } from "../lib/outlets.js";
import { describeOrder, describeSource, moved, sourceType } from "../lib/sources.js";
import { Icon } from "./icons.js";
import { OutletCard } from "./outlet_card.js";

export function Sources({ snapshot, refresh }) {
  const [isBusy, setIsBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const sources = snapshot?.sources ?? [];
  if (sources.length === 0) return null;
  const names = sources.map(({ name }) => name);
  const users = indexUsers(snapshot);
  const bySource = Map.groupBy(snapshot.outlets ?? [], (outlet) => outlet.source);
  const apply = async (order) => {
    setIsBusy(true);
    setProblem(await setSourceOrder(order));
    await refresh();
    setIsBusy(false);
  };
  return html`
    <section class="card" aria-labelledby="sources_title">
      <div class="card_head">
        <h2 id="sources_title">来源</h2>
        ${snapshot.is_source_order_custom && html`<button type="button" class="button button_quiet" disabled=${isBusy} onClick=${() => apply([])}>恢复配置里的顺序</button>`}
      </div>
      ${names.length > 1 && html`<p class="muted" role="status">${describeOrder(snapshot)}</p>`}
      ${problem && html`<p role="alert">${problem}</p>`}
      <ol class="sources">
        ${sources.map((source, index) => html`
          <li key=${source.name}>
            <${SourceDetails} source=${source} outlets=${bySource.get(source.name) ?? []} users=${users} />
            ${names.length > 1 && html`
              <div class="source_actions">
                <button type="button" class="button button_icon" title="提高优先级" aria-label=${`提高 ${source.name} 的优先级`} disabled=${isBusy || index === 0} onClick=${() => apply(moved(names, source.name, -1))}><${Icon} name="upload" /></button>
                <button type="button" class="button button_icon" title="降低优先级" aria-label=${`降低 ${source.name} 的优先级`} disabled=${isBusy || index === names.length - 1} onClick=${() => apply(moved(names, source.name, 1))}><${Icon} name="download" /></button>
              </div>`}
          </li>`)}
      </ol>
    </section>`;
}

// 来源可能有几百个节点，展开后才生成里面的内容
function SourceDetails({ source, outlets, users }) {
  const [isOpen, setIsOpen] = useState(false);
  return html`
    <details class="source" onToggle=${(event) => setIsOpen(event.currentTarget.open)}>
      <summary><span class="source_name">${source.name}</span> <span class="badge">${sourceType(source.type)}</span> <span class="muted">${describeSource(outlets, users)}</span></summary>
      ${isOpen && html`
        <div class="outlets">
          ${[...outlets].sort(compareOutlets(users)).map((outlet) => html`
            <${OutletCard} key=${outlet.name} outlet=${outlet} badges=${(users.get(outlet.name) ?? []).map((name) => `${name} 正在使用`)} isCurrent=${users.has(outlet.name)} />`)}
        </div>`}
    </details>`;
}
