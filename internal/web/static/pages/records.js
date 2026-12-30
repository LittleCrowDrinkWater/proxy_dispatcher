import { html, useMemo, useRef, useState } from "../vendor/htm_preact.js";
import { Segments } from "../components/buttons.js";
import { EventList } from "../components/event_list.js";
import { Icon } from "../components/icons.js";
import { PageHead } from "../components/page_head.js";
import { Mark } from "../components/state_mark.js";
import { read } from "../lib/api.js";
import { clock } from "../lib/format.js";
import { usePolling } from "../lib/polling.js";

const lineLimit = 1000;
const kinds = [["events", "切换记录"], ["logs", "运行日志"]];
const origins = { core: "内核", dispatcher: "调度" };
// 普通日志不加标记，警告和错误才显眼
const tones = { warning: "warning", error: "critical" };

export function RecordsPage({ snapshot, parameter }) {
  const kind = parameter === "logs" ? "logs" : "events";
  return html`
    <${PageHead} title="记录" summary=${kind === "logs" ? "只保留最近的日志，程序退出后清空。网址里可能带有账号信息的部分已经隐藏。" : "最近 100 次切换，程序退出后清空。"} />
    <${Segments} label="记录类型" options=${kinds} value=${kind} onChange=${(name) => { location.hash = `#/records/${name}`; }} />
    ${kind === "logs" ? html`<${Logs} key=${snapshot?.started_at} />` : html`<div class="card"><${EventList} events=${snapshot?.events ?? []} /></div>`}`;
}

function Logs() {
  const [entries, setEntries] = useState([]);
  const [isPaused, setIsPaused] = useState(false);
  const [isProblemOnly, setIsProblemOnly] = useState(false);
  const [keyword, setKeyword] = useState("");
  const latest = useRef(0);
  const { isFailing } = usePolling(() => read(`api/logs?after=${latest.current}`), (added) => {
    if (added.length === 0) return;
    latest.current = added.at(-1).sequence;
    setEntries((known) => [...known, ...added].slice(-lineLimit));
  }, 1000, !isPaused);
  // 页面每秒都会因为速度变化而重画，日志很多时只在内容变化后才重新生成这一部分
  const list = useMemo(() => renderEntries(selectEntries(entries, isProblemOnly, keyword)), [entries, isProblemOnly, keyword]);
  return html`
    <div class="filters">
      <input type="search" placeholder="查找日志" aria-label="查找日志" value=${keyword} onInput=${(event) => setKeyword(event.currentTarget.value)} />
      <label><input type="checkbox" checked=${isProblemOnly} onChange=${(event) => setIsProblemOnly(event.currentTarget.checked)} />只看警告和错误</label>
      <button type="button" class="button" onClick=${() => setIsPaused(!isPaused)}><${Icon} name=${isPaused ? "resume" : "pause"} />${isPaused ? "继续刷新" : "暂停刷新"}</button>
    </div>
    ${list ?? html`<p class="card empty">${isFailing ? "读取不到日志。" : entries.length > 0 ? "没有符合条件的日志。" : "还没有日志。"}</p>`}`;
}

function selectEntries(entries, isProblemOnly, keyword) {
  return entries
    .filter((entry) => !isProblemOnly || entry.level !== "info")
    .filter((entry) => entry.text.toLowerCase().includes(keyword.trim().toLowerCase()))
    .reverse();
}

function renderEntries(entries) {
  if (entries.length === 0) return null;
  return html`
    <ol class="card logs">
      ${entries.map((entry) => html`
        <li key=${entry.sequence}><time class="muted">${clock(entry.at)}</time>${tones[entry.level] ? html`<${Mark} tone=${tones[entry.level]} />` : html`<span></span>`}<span class="muted">${origins[entry.origin] ?? entry.origin}</span><code>${entry.text}</code></li>`)}
    </ol>`;
}
