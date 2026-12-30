import { html, useState } from "../vendor/htm_preact.js";
import { Segments } from "../components/buttons.js";
import { CheckButton } from "../components/check_button.js";
import { ControlDetails } from "../components/control_details.js";
import { OutletCard } from "../components/outlet_card.js";
import { NewService } from "../components/new_service.js";
import { PageHead } from "../components/page_head.js";
import { ServiceSettings } from "../components/service_settings.js";
import { releaseOutlet, selectOutlet } from "../lib/api.js";
import { sourceTitle } from "../lib/labels.js";
import { compareOutlets, displayName, indexUsers, isResponsive } from "../lib/outlets.js";
import { countryTitle } from "../lib/regions.js";

const everything = "";

export function OutletsPage({ snapshot, parameter, refresh }) {
  const [keyword, setKeyword] = useState("");
  const [region, setRegion] = useState("");
  const [isResponsiveOnly, setIsResponsiveOnly] = useState(false);
  const [pending, setPending] = useState("");
  const [problem, setProblem] = useState("");
  const [opened, setOpened] = useState("");
  const services = snapshot?.services ?? [];
  const all = snapshot?.outlets ?? [];
  const service = chosenService(services, parameter);
  const candidates = new Set(service?.candidates ?? []);
  const available = service ? all.filter((outlet) => candidates.has(outlet.name)) : all;
  const matching = available
    .filter((outlet) => !isResponsiveOnly || isResponsive(outlet))
    .filter((outlet) => displayName(outlet, outlet.name).toLowerCase().includes(keyword.trim().toLowerCase()));
  const regions = countRegions(matching);
  const visible = matching.filter((outlet) => !regions.has(region) || outlet.region === region);

  const act = async (outletName, action) => {
    setPending(outletName);
    setProblem(await action());
    await refresh();
    setPending("");
  };
  const open = (name) => { location.hash = `#/outlets/${encodeURIComponent(name || "all")}`; };
  const users = indexUsers(snapshot);
  const manualOnly = new Set(service?.manual_only ?? []);
  const describeUse = (outlet) => {
    if (outlet.name === pending) return ["切换中…"];
    if (!service) return (users.get(outlet.name) ?? []).map((name) => `${name} 正在使用`);
    const badges = manualOnly.has(outlet.name) ? ["仅手动"] : [];
    if (outlet.name === service.current) badges.unshift(service.is_pinned ? "已固定" : "正在使用");
    return badges;
  };

  const tabs = [...services.map(({ name }) => [name, name]), [everything, "全部出口"]];
  return html`
    <${PageHead} title="出口" summary=${all.length > 0 ? `共 ${all.length} 个，${all.filter(isResponsive).length} 个有响应` : "还没有读到出口。"}>
      <${CheckButton} snapshot=${snapshot} refresh=${refresh} />
    </${PageHead}>
    <div class="filters">
      <${Segments} label="服务" options=${tabs} value=${service?.name ?? everything} onChange=${open} />
      ${services.length > 0 && html`<button type="button" class="button button_quiet" aria-haspopup="dialog" onClick=${() => setOpened("new")}>添加服务</button>`}
    </div>
    ${opened === "new" && html`<${NewService} refresh=${refresh} onAdded=${(name) => { open(name); setOpened("settings"); }} onClose=${() => setOpened("")} />`}
    ${service && html`<${Selection} service=${service} isBusy=${pending !== ""} onRelease=${() => act(service.current, () => releaseOutlet(service.name))} onSettings=${() => setOpened("settings")} />`}
    ${service && opened === "settings" && html`<${ServiceSettings} key=${service.name} name=${service.name} snapshot=${snapshot} refresh=${refresh} onClose=${() => setOpened("")} onRename=${(name) => { setOpened(""); open(name); }} onDelete=${() => { setOpened(""); open(""); }} />`}
    ${problem && html`<p class="notice" role="alert">${problem}</p>`}
    <div class="filters">
      <input type="search" placeholder="按名称查找" aria-label="按名称查找出口" value=${keyword} onInput=${(event) => setKeyword(event.currentTarget.value)} />
      <label><input type="checkbox" checked=${isResponsiveOnly} onChange=${(event) => setIsResponsiveOnly(event.currentTarget.checked)} />只看有响应的</label>
      ${regions.size > 1 && html`
        <div class="chips" role="group" aria-label="地区">
          <button type="button" aria-pressed=${!regions.has(region)} onClick=${() => setRegion("")}>全部地区</button>
          ${[...regions].map(([title, count]) => html`<button key=${title} type="button" aria-pressed=${title === region} onClick=${() => setRegion(title)}>${countryTitle(title)} ${count}</button>`)}
        </div>`}
    </div>
    ${visible.length === 0 && html`<p class="card empty">${available.length === 0 ? "没有可以使用的出口。" : "没有符合条件的出口。"}</p>`}
    ${groupBySource(visible, service).map(([source, outlets]) => html`
      <section key=${source} aria-label=${sourceTitle(source)}>
        <h2 class="source_title">${sourceTitle(source)} <span class="muted">${outlets.length} 个</span></h2>
        <div class="outlets">
          ${outlets.sort(compareOutlets(service ? new Set([service.current]) : users)).map((outlet) => html`
            <${OutletCard} key=${outlet.name} outlet=${outlet} badges=${describeUse(outlet)}
              isCurrent=${service ? outlet.name === service.current : users.has(outlet.name)}
              isDisabled=${pending !== "" || (service?.is_pinned && outlet.name === service.current)}
              onChoose=${service && ((name) => act(name, () => selectOutlet(service.name, name)))} />`)}
        </div>
      </section>`)}
    <${ControlDetails} control=${snapshot?.control} />`;
}

function Selection({ service, isBusy, onRelease, onSettings }) {
  return html`
    <p class="selection">
      ${service.is_pinned ? "已手动固定，失效时会自动换到可用的出口。" : "正在自动选择。点击卡片可以固定使用它，旧连接会断开重连。"}
      ${service.manual_only?.length > 0 && "标着「仅手动」的不参与自动选择。"}
      ${service.is_pinned && html`<button type="button" class="button" disabled=${isBusy} onClick=${onRelease}>恢复自动</button>`}
      <button type="button" class="button" aria-haspopup="dialog" onClick=${onSettings}>编辑服务</button>
    </p>`;
}

// 没有指定服务时先显示默认服务，它最常需要切换
function chosenService(services, parameter) {
  if (parameter === "all") return undefined;
  return services.find(({ name }) => name === parameter) ?? services.find((service) => service.is_default) ?? services[0];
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
