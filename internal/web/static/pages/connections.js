import { html, useState } from "../vendor/htm_preact.js";
import { ConfirmButton } from "../components/buttons.js";
import { Icon } from "../components/icons.js";
import { PageHead } from "../components/page_head.js";
import { RuleDialog } from "../components/rule_dialog.js";
import { closeConnection, closeConnections } from "../lib/api.js";
import { useConnections } from "../lib/connections.js";
import { bytes, elapsed, speed } from "../lib/format.js";
import { describeRule } from "../lib/labels.js";
import { displayName, indexOutlets } from "../lib/outlets.js";
import { canSetRule, suggestRules } from "../lib/page_rules.js";

const rowLimit = 200;
const everyService = "*";

const columns = [
  { key: "host", title: "目标", valueOf: (connection) => connection.host },
  { key: "route", title: "出口", valueOf: (connection) => `${connection.service} ${connection.outlet}` },
  { key: "speed", title: "速度", isNumber: true, valueOf: (connection) => connection.download_speed + connection.upload_speed },
  { key: "traffic", title: "流量", isNumber: true, valueOf: (connection) => connection.download + connection.upload },
  { key: "age", title: "时长", isNumber: true, valueOf: (connection) => -Date.parse(connection.started_at) },
];

export function ConnectionsPage({ snapshot }) {
  const [isPaused, setIsPaused] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [service, setService] = useState(everyService);
  const [order, setOrder] = useState({ key: "age", isDescending: false });
  const [problem, setProblem] = useState("");
  const [edited, setEdited] = useState(null);
  const { connections, refresh } = useConnections(1000, !isPaused);
  const outlets = indexOutlets(snapshot);
  const rows = (connections ?? []).map((connection) => ({ ...connection, outlet_title: displayName(outlets.get(connection.outlet), connection.outlet), rule: describeRule(connection.rule_kind, connection.rule_value).text }));
  const visible = rows
    .filter((row) => service === everyService || row.service === service)
    .filter((row) => [row.host, row.process, row.outlet_title, row.service, row.rule].join(" ").toLowerCase().includes(keyword.trim().toLowerCase()))
    .sort(comparing(order));
  const act = async (action) => {
    setProblem(await action());
    await refresh();
  };
  return html`
    <${PageHead} title="连接" summary=${connections ? `${connections.length} 个连接，不含检测出口产生的` : "正在读取…"}>
      <button type="button" class="button" onClick=${() => setIsPaused(!isPaused)}><${Icon} name=${isPaused ? "resume" : "pause"} />${isPaused ? "继续刷新" : "暂停刷新"}</button>
      <${ConfirmButton} label="全部断开" confirmLabel="再点一次全部断开" isDisabled=${rows.length === 0} onConfirm=${() => act(closeConnections)} />
    </${PageHead}>
    ${problem && html`<p class="notice" role="alert">${problem}</p>`}
    <div class="filters">
      <input type="search" placeholder="查找网址、程序或出口" aria-label="查找连接" value=${keyword} onInput=${(event) => setKeyword(event.currentTarget.value)} />
      <label>服务
        <select value=${service} onChange=${(event) => setService(event.currentTarget.value)}>
          <option value=${everyService}>全部</option>
          ${(snapshot?.services ?? []).map(({ name }) => html`<option key=${name} value=${name}>${name}</option>`)}
          <option value="">固定直连</option>
        </select>
      </label>
    </div>
    ${visible.length === 0
      ? html`<p class="card empty">${rows.length > 0 ? "没有符合条件的连接。" : `现在没有连接。把程序的代理设为 127.0.0.1:${snapshot?.listen_port ?? ""} 后，它的连接会显示在这里。`}</p>`
      : html`
        <div class="table_frame">
          <table class="connections">
            <thead><tr>
              ${columns.map((column) => html`<${SortableHeader} key=${column.key} column=${column} order=${order} onChange=${setOrder} />`)}
              <th scope="col"><span class="hidden_text">操作</span></th>
            </tr></thead>
            <tbody>${visible.slice(0, rowLimit).map((row) => html`<${ConnectionRow} key=${row.id} row=${row} onClose=${() => act(() => closeConnection(row.id))} onEdit=${() => setEdited(row)} />`)}</tbody>
          </table>
        </div>`}
    ${edited && html`<${RuleDialog} key=${edited.id} connection=${edited} services=${snapshot?.services} onClose=${() => setEdited(null)} />`}
    ${visible.length > rowLimit && html`<p class="muted">只显示前 ${rowLimit} 个，还有 ${visible.length - rowLimit} 个，可以用查找缩小范围。</p>`}`;
}

function ConnectionRow({ row, onClose, onEdit }) {
  const canEdit = canSetRule(row) && suggestRules(row).length > 0;
  return html`
    <tr>
      <td><span class="main_line">${row.host}<span class="muted">:${row.port}</span></span><span class="muted">${row.process || "未知程序"} · ${row.network.toUpperCase()}</span></td>
      <td><span class="main_line">${row.outlet_title}</span><span class="muted">${row.service || "固定直连"} · ${row.rule}</span></td>
      <td class="number"><${Pair} download=${speed(row.download_speed)} upload=${speed(row.upload_speed)} /></td>
      <td class="number"><${Pair} download=${bytes(row.download)} upload=${bytes(row.upload)} /></td>
      <td class="number">${elapsed(row.started_at)}</td>
      <td class="row_actions">${canEdit && html`<button type="button" class="button button_quiet button_icon" title="设置以后走哪里" aria-label=${`设置 ${row.host} 以后走哪里`} onClick=${onEdit}><${Icon} name="rules" /></button>`}<button type="button" class="button button_quiet button_icon" title="断开" aria-label=${`断开 ${row.host}`} onClick=${onClose}><${Icon} name="close" /></button></td>
    </tr>`;
}

function Pair({ download, upload }) {
  return html`<span class="pair"><${Icon} name="download" /><span class="hidden_text">下载</span>${download}</span><span class="pair muted"><${Icon} name="upload" /><span class="hidden_text">上传</span>${upload}</span>`;
}

function SortableHeader({ column, order, onChange }) {
  const isActive = order.key === column.key;
  const direction = order.isDescending ? "descending" : "ascending";
  // 数值从大到小看更有用，时长从最新的开始看
  const toggle = () => onChange({ key: column.key, isDescending: isActive ? !order.isDescending : column.isNumber && column.key !== "age" });
  return html`
    <th scope="col" class=${column.isNumber ? "number" : ""} aria-sort=${isActive ? direction : undefined}>
      <button type="button" class="sort" onClick=${toggle}>${column.title}<span aria-hidden="true">${isActive ? (order.isDescending ? "↓" : "↑") : ""}</span></button>
    </th>`;
}

function comparing({ key, isDescending }) {
  const { valueOf } = columns.find((column) => column.key === key);
  const sign = isDescending ? -1 : 1;
  return (left, right) => {
    const [first, second] = [valueOf(left), valueOf(right)];
    const difference = typeof first === "string" ? first.localeCompare(second, "zh-CN") : first - second;
    // 数值相同时按编号排，否则每次刷新顺序都可能变化
    return sign * difference || left.id.localeCompare(right.id);
  };
}
