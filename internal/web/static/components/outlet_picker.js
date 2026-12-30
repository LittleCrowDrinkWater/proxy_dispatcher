import { html, useState } from "../vendor/htm_preact.js";
import { releaseOutlet, selectOutlet } from "../lib/api.js";
import { sourceTitle } from "../lib/labels.js";
import { compareOutlets, displayName, indexUsers, isResponsive } from "../lib/outlets.js";
import { countryTitle } from "../lib/regions.js";
import { OutletCard } from "./outlet_card.js";

// OutletPicker 列出服务可以使用的出口，点击就固定使用。没有指定服务时列出全部出口，只能看。
export function OutletPicker({ snapshot, service, refresh, hasFocus, onEdit, onChosen }) {
  const [keyword, setKeyword] = useState("");
  const [region, setRegion] = useState("");
  const [isResponsiveOnly, setIsResponsiveOnly] = useState(false);
  const [pending, setPending] = useState("");
  const [problem, setProblem] = useState("");
  const all = snapshot?.outlets ?? [];
  const candidates = new Set(service?.candidates ?? []);
  const available = service ? all.filter((outlet) => candidates.has(outlet.name)) : all;
  const matching = available
    .filter((outlet) => !isResponsiveOnly || isResponsive(outlet))
    .filter((outlet) => displayName(outlet, outlet.name).toLowerCase().includes(keyword.trim().toLowerCase()));
  const regions = countRegions(matching);
  const visible = matching.filter((outlet) => !regions.has(region) || outlet.region === region);

  const act = async (outletName, action) => {
    setPending(outletName);
    const reason = await action();
    setProblem(reason);
    await refresh();
    setPending("");
    if (!reason) onChosen?.();
  };
  const users = indexUsers(snapshot);
  const manualOnly = new Set(service?.manual_only ?? []);
  const describeUse = (outlet) => {
    if (outlet.name === pending) return ["切换中…"];
    if (!service) return (users.get(outlet.name) ?? []).map((name) => `${name} 正在使用`);
    const badges = manualOnly.has(outlet.name) ? ["仅手动"] : [];
    if (outlet.name === service.current) badges.unshift(service.is_pinned ? "已固定" : "正在使用");
    return badges;
  };

  return html`
    ${service && html`<${Selection} service=${service} isBusy=${pending !== ""} onRelease=${() => act(service.current, () => releaseOutlet(service.name))} onEdit=${onEdit} />`}
    ${problem && html`<p class="notice" role="alert">${problem}</p>`}
    <div class="filters">
      <input type="search" autofocus=${hasFocus} placeholder="按名称查找" aria-label="按名称查找出口" value=${keyword} onInput=${(event) => setKeyword(event.currentTarget.value)} />
      <label><input type="checkbox" checked=${isResponsiveOnly} onChange=${(event) => setIsResponsiveOnly(event.currentTarget.checked)} />只看有响应的</label>
      ${regions.size > 1 && html`
        <div class="chips" role="group" aria-label="地区">
          <button type="button" aria-pressed=${!regions.has(region)} onClick=${() => setRegion("")}>全部地区</button>
          ${[...regions].map(([title, count]) => html`<button key=${title} type="button" aria-pressed=${title === region} onClick=${() => setRegion(title)}>${countryTitle(title)} ${count}</button>`)}
        </div>`}
      <span class="muted">测一次网速约用 5 MB 流量，结果不影响自动选择。</span>
    </div>
    ${visible.length === 0 && html`<p class="card empty">${available.length === 0 ? "没有可以使用的出口。" : "没有符合条件的出口。"}</p>`}
    ${groupBySource(visible, service).map(([source, outlets]) => html`
      <section key=${source} aria-label=${sourceTitle(source)}>
        <h2 class="source_title">${sourceTitle(source)} <span class="muted">${outlets.length} 个</span></h2>
        <div class="outlets">
          ${outlets.sort(compareOutlets(service ? new Set([service.current]) : users)).map((outlet) => html`
            <${OutletCard} key=${outlet.name} outlet=${outlet} speed=${snapshot.speeds?.[outlet.name]} refresh=${refresh} badges=${describeUse(outlet)}
              isCurrent=${service ? outlet.name === service.current : users.has(outlet.name)}
              isDisabled=${pending !== "" || (service?.is_pinned && outlet.name === service.current)}
              onChoose=${service && ((name) => act(name, () => selectOutlet(service.name, name)))} />`)}
        </div>
      </section>`)}`;
}

function Selection({ service, isBusy, onRelease, onEdit }) {
  return html`
    <p class="selection">
      ${service.is_pinned ? "已手动固定，失效时会自动换到可用的出口。" : "正在自动选择。点击卡片可以固定使用它，旧连接会断开重连。"}
      ${service.manual_only?.length > 0 && "标着「仅手动」的不参与自动选择。"}
      ${service.is_pinned && html`<button type="button" class="button" disabled=${isBusy} onClick=${onRelease}>恢复自动</button>`}
      ${onEdit && html`<button type="button" class="button" aria-haspopup="dialog" onClick=${onEdit}>编辑服务</button>`}
    </p>`;
}

function countRegions(outlets) {
  const counts = new Map();
  for (const { region } of outlets) {
    if (region) counts.set(region, (counts.get(region) ?? 0) + 1);
  }
  return new Map([...counts].sort(([, left], [, right]) => right - left));
}

// 来源按服务配置里的优先顺序排列
function groupBySource(outlets, service) {
  const order = new Map((service?.candidates ?? []).map((name, index) => [name, index]));
  const sorted = [...outlets].sort((left, right) => (order.get(left.name) ?? 0) - (order.get(right.name) ?? 0));
  return [...Map.groupBy(sorted, (outlet) => outlet.source)];
}
