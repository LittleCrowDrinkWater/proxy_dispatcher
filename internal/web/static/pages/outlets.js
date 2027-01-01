import { html, useState } from "../vendor/htm_preact.js";
import { Segments } from "../components/buttons.js";
import { CheckButton } from "../components/check_button.js";
import { ControlDetails } from "../components/control_details.js";
import { NewService } from "../components/new_service.js";
import { OutletPicker } from "../components/outlet_picker.js";
import { PageHead } from "../components/page_head.js";
import { ServiceSettings } from "../components/service_settings.js";
import { isResponsive } from "../lib/outlets.js";

const everything = "";

export function OutletsPage({ snapshot, parameter, refresh }) {
  const [opened, setOpened] = useState("");
  const services = snapshot?.services ?? [];
  const all = snapshot?.outlets ?? [];
  const service = chosenService(services, parameter);
  const open = (name) => { location.hash = `#/outlets/${encodeURIComponent(name || "all")}`; };
  const tabs = [...services.map(({ name }) => [name, name]), [everything, "全部出口"]];
  return html`
    <${PageHead} title="出口" summary=${all.length > 0 ? `共 ${all.length} 个，${all.filter(isResponsive).length} 个有响应` : "还没有读到出口。"}>
      <${CheckButton} snapshot=${snapshot} refresh=${refresh} />
    </${PageHead}>
    <div class="filters">
      <${Segments} label="服务" options=${tabs} value=${service?.name ?? everything} onChange=${open} />
      ${services.length > 0 && html`<button type="button" class="button button_quiet" aria-haspopup="dialog" onClick=${() => setOpened("new")}>添加服务</button>`}
    </div>
    ${opened === "new" && html`<${NewService} removed=${snapshot?.removed_services ?? []} refresh=${refresh} onAdded=${(name) => { open(name); setOpened("settings"); }} onClose=${() => setOpened("")} />`}
    ${service && opened === "settings" && html`<${ServiceSettings} key=${service.name} name=${service.name} snapshot=${snapshot} refresh=${refresh} onClose=${() => setOpened("")} onRename=${(name) => { setOpened(""); open(name); }} onDelete=${() => { setOpened(""); open(""); }} />`}
    <${OutletPicker} snapshot=${snapshot} service=${service} refresh=${refresh} onEdit=${() => setOpened("settings")} />
    <${ControlDetails} control=${snapshot?.control} />`;
}

// 没有指定服务时先显示默认服务，它最常需要切换
function chosenService(services, parameter) {
  if (parameter === "all") return undefined;
  return services.find(({ name }) => name === parameter) ?? services.find((service) => service.is_default) ?? services[0];
}
