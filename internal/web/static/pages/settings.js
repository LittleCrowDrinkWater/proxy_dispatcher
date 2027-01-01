import { html, useState } from "../vendor/htm_preact.js";
import { ConfigurationTransfer } from "../components/configuration_transfer.js";
import { PageHead } from "../components/page_head.js";
import { Program } from "../components/program.js";
import { Setting } from "../components/setting.js";
import { Mark } from "../components/state_mark.js";
import { resetPreferences, savePreferences } from "../lib/api.js";
import { useData } from "../lib/polling.js";
import { changedFields, explainFailure, formOf, readForm } from "../lib/preferences.js";

const onOff = (isOn) => (isOn ? "打开" : "关闭");

const originals = {
  tray_icon: onOff,
  china_direct: onOff,
  foreign_dns_via_proxy: onOff,
  strict_route: onOff,
  interface_name: (name) => name || "自动",
  direct_dns: (servers) => servers.join(" ") || "跟随系统",
};

export function SettingsPage({ parameter, isRestarting, onRestart }) {
  const { data, refresh } = useData("api/preferences", 5000, !isRestarting);
  const [draft, setDraft] = useState({});
  const [problem, setProblem] = useState("");
  const [isSaving, setIsSaving] = useState(false);
  if (!data) return html`<${PageHead} title="设置" summary="正在读取。" />`;

  const { values, configured, has_file: hasFile, adapters, failure } = data;
  const form = { ...formOf(values), ...draft };
  const wanted = readForm(form);
  const isChanged = changedFields(wanted, values).length > 0;
  const customized = changedFields(values, configured);
  const isBusy = isSaving || isRestarting;
  const original = (name) => (customized.includes(name) ? `${hasFile ? "config.yaml 里" : "默认"}是「${(originals[name] ?? String)(configured[name])}」` : undefined);

  const apply = async (action, webPort) => {
    setIsSaving(true);
    const reason = await action();
    setProblem(reason);
    if (reason) await refresh();
    else {
      setDraft({});
      onRestart(webPort);
    }
    setIsSaving(false);
  };
  const save = (event) => {
    event.preventDefault();
    apply(() => savePreferences(wanted), wanted.web_port);
  };
  const change = (name, value) => {
    setProblem("");
    setDraft({ ...draft, [name]: value });
  };
  const text = (name, attributes) => html`
    <input type="text" id=${name} aria-describedby=${`${name}_note`} autocomplete="off" spellcheck=${false} disabled=${isBusy} value=${form[name]} onInput=${(event) => change(name, event.currentTarget.value)} ...${attributes} />`;
  const checkbox = (name) => html`
    <input type="checkbox" id=${name} aria-describedby=${`${name}_note`} disabled=${isBusy} checked=${form[name]} onChange=${(event) => change(name, event.currentTarget.checked)} />`;
  const adapterOptions = [...new Set([...adapters, form.interface_name].filter(Boolean))];

  return html`
    <${PageHead} title="设置" summary=${hasFile ? "在这里改过的优先于 config.yaml，没改过的继续跟随它。" : "改过的设置在更新程序之后仍然保留。"} />
    ${parameter === "moved" && html`<p class="notice" role="status"><${Mark} tone="good" />页面已经换到这个地址，收藏过的网址要跟着改。</p>`}
    ${failure && html`<p class="notice" role="alert"><${Mark} tone="warning" />保存过的设置没有使用。${explainFailure(failure)}</p>`}
    <${Program} isRestarting=${isRestarting} onRestart=${onRestart} />
    <${ConfigurationTransfer} isRestarting=${isRestarting} onRestart=${onRestart} />
    <form class="settings" onSubmit=${save}>
      <section class="card" aria-labelledby="ports_title">
        <h2 id="ports_title">端口</h2>
        <${Setting} name="listen_port" title="代理端口" original=${original("listen_port")} note="其他程序连接代理用的端口。系统代理和 TUN 会自动跟着改，手动填过旧地址的程序要自己改。">${text("listen_port", { inputmode: "numeric", maxlength: 5 })}<//>
        <${Setting} name="web_port" title="页面端口" original=${original("web_port")} note="这个页面的端口。改了之后会自动跳到新的地址。">${text("web_port", { inputmode: "numeric", maxlength: 5 })}<//>
      </section>
      <section class="card" aria-labelledby="direct_title">
        <h2 id="direct_title">直连</h2>
        <${Setting} name="china_direct" title="国内网站直连" original=${original("china_direct")} note="中国大陆的 IP 不经过代理。第一次打开时会下载约 9 MB 的 IP 数据库。">${checkbox("china_direct")}<//>
        <${Setting} name="foreign_dns_via_proxy" title="国外域名经过代理查询" original=${original("foreign_dns_via_proxy")} note="国内的 DNS 服务商看不到你访问了哪些国外网站。第一次打开时会下载约 4 MB 的域名名单。公司或学校内部的网站打不开时，在规则页把它设为直连，或者关掉这一项。">${checkbox("foreign_dns_via_proxy")}<//>
        <${Setting} name="interface_name" title="直连使用的网卡" original=${original("interface_name")} note="一般选自动。其他代理客户端的 TUN 开着时，选上网用的那块网卡，才是真正的直连。">
          <select id="interface_name" aria-describedby="interface_name_note" disabled=${isBusy} value=${form.interface_name} onChange=${(event) => change("interface_name", event.currentTarget.value)}>
            <option value="">自动</option>
            ${adapterOptions.map((name) => html`<option key=${name} value=${name}>${adapters.includes(name) ? name : `${name}（没有连接）`}</option>`)}
          </select>
        <//>
        <${Setting} name="direct_dns" title="直连使用的 DNS" original=${original("direct_dns")} note="留空就用系统的。可以填 223.5.5.5 或 https://223.5.5.5/dns-query，多个用空格隔开。">${text("direct_dns", { class: "setting_long", placeholder: "跟随系统" })}<//>
      </section>
      <section class="card" aria-labelledby="other_title">
        <h2 id="other_title">其他</h2>
        <${Setting} name="tray_icon" title="托盘图标" original=${original("tray_icon")} note="在任务栏右边显示图标，点击后打开这个页面。没有可用的出口、TUN 打不开这类需要你处理的问题，也由它弹出通知。">${checkbox("tray_icon")}<//>
        <${Setting} name="strict_route" title="TUN 严格路由" original=${original("strict_route")} note="防止 Windows 同时向其他网卡查询 DNS。打开 TUN 后个别程序或虚拟机连不上网络时，可以试着关掉。">${checkbox("strict_route")}<//>
      </section>
      <div class="settings_actions">
        <button type="submit" class="button button_main" disabled=${isBusy || !isChanged}>${isSaving ? "正在检查…" : "保存并重启代理"}</button>
        ${isChanged && html`<button type="button" class="button button_quiet" disabled=${isBusy} onClick=${() => { setDraft({}); setProblem(""); }}>放弃改动</button>`}
        ${customized.length > 0 && html`<button type="button" class="button" disabled=${isBusy} onClick=${() => apply(resetPreferences, configured.web_port)}>全部恢复成${hasFile ? " config.yaml 里的" : "默认值"}</button>`}
        <span class="muted">重启时网络会中断几秒，现有的连接会断开。</span>
        ${problem && html`<p role="alert">${problem}</p>`}
      </div>
    </form>`;
}
