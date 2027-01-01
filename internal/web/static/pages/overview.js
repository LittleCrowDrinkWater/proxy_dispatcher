import { html, useState } from "../vendor/htm_preact.js";
import { CheckButton } from "../components/check_button.js";
import { Entrance } from "../components/entrance.js";
import { EventList } from "../components/event_list.js";
import { NewService } from "../components/new_service.js";
import { OutletDialog } from "../components/outlet_dialog.js";
import { PageHead } from "../components/page_head.js";
import { ServiceCard } from "../components/service_card.js";
import { ServiceSettings } from "../components/service_settings.js";
import { SiteChecks } from "../components/site_checks.js";
import { Sources } from "../components/sources.js";
import { SystemProxy } from "../components/system_proxy.js";
import { Tun } from "../components/tun.js";
import { TrafficPanel } from "../components/traffic_panel.js";
import { summarizeByService, useConnections } from "../lib/connections.js";
import { indexOutlets } from "../lib/outlets.js";
import { useData } from "../lib/polling.js";
import { describeSchedule, needsSource } from "../lib/summary.js";

const recentEvents = 5;

export function OverviewPage({ snapshot, isConnected, traffic, refresh }) {
  const isStarted = snapshot?.phase !== "starting";
  const { connections } = useConnections(2000, isStarted);
  const { data: rules, refresh: refreshRules } = useData("api/page_rules", 3000, isStarted);
  // 正在显示的弹框，以及它针对的服务
  const [opened, setOpened] = useState({ dialog: "", service: "" });
  const outlets = indexOutlets(snapshot);
  const usages = summarizeByService(connections);
  const services = snapshot?.services ?? [];
  const open = (dialog, service = "") => setOpened({ dialog, service });
  const close = () => open("");
  const switched = opened.dialog === "switch" && services.find(({ name }) => name === opened.service);
  const refreshServices = () => Promise.all([refresh(), refreshRules()]);
  // 第一次使用时先要添加来源，所以放到最前面。key 让它换位置时保留正在显示的弹框
  const isFirstUse = snapshot && needsSource(snapshot);
  const sources = html`<${Sources} key="sources" snapshot=${snapshot} refresh=${refresh} />`;
  return html`
    <${PageHead} title="概览" summary=${describeSchedule(snapshot, isConnected)}><${CheckButton} snapshot=${snapshot} refresh=${refresh} /></${PageHead}>
    ${isFirstUse && sources}
    <${SystemProxy} snapshot=${snapshot} isConnected=${isConnected} refresh=${refresh} />
    <${Tun} snapshot=${snapshot} isConnected=${isConnected} refresh=${refresh} />
    <div class="section_head">
      <h2>服务</h2>
      ${services.length > 0 && html`<button type="button" class="button" aria-haspopup="dialog" onClick=${() => open("new")}>添加服务</button>`}
    </div>
    ${opened.dialog === "new" && html`<${NewService} removed=${snapshot?.removed_services ?? []} refresh=${refresh} onAdded=${(name) => open("edit", name)} onClose=${close} />`}
    <div class="services">
      ${services.length === 0 && html`<p class="card empty">${snapshot?.listen_port_conflict ? "代理端口空出来之后才会启动。" : "正在读取节点并启动代理，通常需要十几秒。"}</p>`}
      ${services.map((service) => html`<${ServiceCard} key=${service.name} service=${service} rules=${rules} outlets=${outlets} snapshot=${snapshot} usage=${usages.get(service.name)} refresh=${refresh} onSwitch=${() => open("switch", service.name)} onEdit=${() => open("edit", service.name)} />`)}
    </div>
    ${switched && html`<${OutletDialog} service=${switched} snapshot=${snapshot} refresh=${refresh} onClose=${close} />`}
    ${opened.dialog === "edit" && html`<${ServiceSettings} key=${opened.service} name=${opened.service} snapshot=${snapshot} refresh=${refreshServices} onClose=${close} onRename=${close} onDelete=${close} />`}
    ${!isFirstUse && sources}
    <${TrafficPanel} traffic=${traffic} connectionCount=${connections?.length} />
    <div class="columns">
      <${SiteChecks} outlets=${outlets} />
      <${Entrance} port=${snapshot?.listen_port ?? ""} />
    </div>
    <section class="card" aria-labelledby="recent_title">
      <div class="card_head"><h2 id="recent_title">最近切换</h2><a href="#/records">全部记录</a></div>
      <${EventList} events=${(snapshot?.events ?? []).slice(0, recentEvents)} />
    </section>`;
}
