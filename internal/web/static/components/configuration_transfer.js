import { html, useRef, useState } from "../vendor/htm_preact.js";
import { exportConfiguration, importConfiguration } from "../lib/api.js";
import { describeReport, momentOf, readTransfer, transferFileName, validities } from "../lib/transfer.js";
import { Dialog } from "./dialog.js";
import { Setting } from "./setting.js";
import { Mark } from "./state_mark.js";

// ConfigurationTransfer 把设置带到另一台电脑
export function ConfigurationTransfer({ isRestarting, onRestart }) {
  const [hours, setHours] = useState(24);
  const [isExporting, setIsExporting] = useState(false);
  const [expiresAt, setExpiresAt] = useState("");
  const [chosen, setChosen] = useState(null);
  const [report, setReport] = useState(null);
  const [problem, setProblem] = useState("");
  const input = useRef(null);

  const save = async () => {
    setIsExporting(true);
    setExpiresAt("");
    const { file, problem: reason } = await exportConfiguration(hours);
    setProblem(reason);
    if (file) {
      download(file);
      setExpiresAt(file.expires_at);
    }
    setIsExporting(false);
  };
  const choose = async (event) => {
    const [picked] = event.currentTarget.files;
    // 清空之后，再选同一个文件也会触发
    event.currentTarget.value = "";
    if (!picked) return;
    const { file, problem: reason } = readTransfer(await picked.text());
    setProblem(reason);
    setReport(null);
    setChosen(file ?? null);
  };
  const finish = (result) => {
    setChosen(null);
    setReport(result);
    onRestart(Number(location.port));
  };
  return html`
    <section class="card" aria-labelledby="transfer_title">
      <h2 id="transfer_title">在另一台电脑上使用</h2>
      <${Setting} name="export_hours" title="导出设置" note="包括来源、服务、规则和来源的顺序。端口、网卡、DNS 和 TUN 这些每台电脑不同的不包括在内。过了有效期就不能再导入。">
        <div class="setting_controls">
          <select id="export_hours" aria-describedby="export_hours_note" disabled=${isExporting} value=${hours} onChange=${(event) => setHours(Number(event.currentTarget.value))}>
            ${validities.map(([value, title]) => html`<option key=${value} value=${value}>${title}内有效</option>`)}
          </select>
          <button type="button" class="button" disabled=${isExporting || isRestarting} onClick=${save}>${isExporting ? "正在导出…" : "导出"}</button>
        </div>
      <//>
      ${expiresAt && html`<div class="setting_result" role="status"><${Mark} tone="warning" /><p>已经导出，${momentOf(expiresAt)} 之前可以导入。文件没有加密，打开就能看到订阅地址和节点密码，过期之后也一样，用完请删掉。</p></div>`}
      <${Setting} name="import_file" title="导入设置" note="选择另一台电脑导出的文件，取代这台电脑现在的来源、服务和规则。">
        <button type="button" id="import_file" class="button" aria-haspopup="dialog" aria-describedby="import_file_note" disabled=${isRestarting} onClick=${() => input.current.click()}>选择文件…</button>
        <input type="file" accept=".json,application/json" ref=${input} hidden onChange=${choose} />
      <//>
      ${problem && html`<p role="alert">${problem}</p>`}
      ${report && html`
        <div class="setting_result" role="status">
          <${Mark} tone="good" />
          <div>
            <p>${isRestarting ? "已经导入，正在重启代理。" : "已经导入。"}</p>
            ${describeReport(report).map((text) => html`<p key=${text} class="muted">${text}</p>`)}
          </div>
        </div>`}
      ${chosen && html`<${ImportDialog} file=${chosen} onClose=${() => setChosen(null)} onDone=${finish} />`}
    </section>`;
}

function ImportDialog({ file, onClose, onDone }) {
  const [isBusy, setIsBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const confirm = async () => {
    setIsBusy(true);
    const { report, problem: reason } = await importConfiguration(file);
    if (report) onDone(report);
    else {
      setProblem(reason);
      setIsBusy(false);
    }
  };
  const actions = html`
    <button type="button" class="button button_main" disabled=${isBusy} onClick=${confirm}>${isBusy ? "正在检查…" : "导入并重启代理"}</button>
    <button type="button" class="button button_quiet" disabled=${isBusy} onClick=${onClose}>取消</button>
    ${problem && html`<p role="alert">${problem}</p>`}`;
  return html`
    <${Dialog} title="导入设置？" onClose=${() => isBusy || onClose()} actions=${actions}>
      <p>这个文件在 ${momentOf(file.exported_at)} 导出，${momentOf(file.expires_at)} 过期。</p>
      <p>它会取代这台电脑现在的来源、服务和规则，原来的会另存一份。网络会中断几秒，现有的连接会断开。</p>
      <p class="muted">只导入自己导出的文件：里面的节点能看到你访问了哪些网站。</p>
    <//>`;
}

function download(file) {
  const address = URL.createObjectURL(new Blob([JSON.stringify(file, null, 2)], { type: "application/json" }));
  const link = document.createElement("a");
  link.href = address;
  link.download = transferFileName(file.exported_at);
  link.click();
  setTimeout(() => URL.revokeObjectURL(address), 10000);
}
