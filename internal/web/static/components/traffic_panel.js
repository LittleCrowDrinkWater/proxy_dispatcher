import { html, useState } from "../vendor/htm_preact.js";
import { bytes, clock, speed } from "../lib/format.js";
import { currentRates } from "../lib/traffic.js";
import { TrafficChart } from "./traffic_chart.js";

const rowDuration = 10 * 1000;

export function TrafficPanel({ traffic, connectionCount }) {
  const [isTable, setIsTable] = useState(false);
  const samples = traffic?.samples ?? [];
  const rates = currentRates(traffic);
  return html`
    <section class="card" aria-labelledby="traffic_title">
      <div class="card_head">
        <h2 id="traffic_title">实时速度</h2>
        <button type="button" class="button button_quiet" onClick=${() => setIsTable(!isTable)}>${isTable ? "看曲线" : "看数据表"}</button>
      </div>
      <dl class="figures">
        <div><dt><span class="line_key download"></span>下载</dt><dd>${speed(rates.download)}</dd></div>
        <div><dt><span class="line_key upload"></span>上传</dt><dd>${speed(rates.upload)}</dd></div>
        <div><dt>当前连接</dt><dd>${connectionCount ?? "—"}</dd></div>
        <div><dt>累计下载</dt><dd>${bytes(traffic?.download_total ?? 0)}</dd></div>
        <div><dt>累计上传</dt><dd>${bytes(traffic?.upload_total ?? 0)}</dd></div>
      </dl>
      ${isTable ? html`<${TrafficTable} samples=${samples} />` : html`<${TrafficChart} samples=${samples} />`}
      <p class="muted card_note">最近 5 分钟，包含检测出口用掉的少量流量。累计从内核启动时算起。</p>
    </section>`;
}

function TrafficTable({ samples }) {
  return html`
    <div class="table_frame traffic_table">
      <table>
        <thead><tr><th scope="col">时间</th><th scope="col" class="number">平均下载</th><th scope="col" class="number">平均上传</th></tr></thead>
        <tbody>
          ${averages(samples).map((row) => html`<tr key=${row.at}><td>${clock(row.at)}</td><td class="number">${speed(row.download)}</td><td class="number">${speed(row.upload)}</td></tr>`)}
        </tbody>
      </table>
    </div>`;
}

// 按整 10 秒分组，每秒更新时只有最新一行变化
function averages(samples) {
  const groups = Map.groupBy(samples, (sample) => Math.floor(Date.parse(sample.at) / rowDuration) * rowDuration);
  const rows = [...groups].map(([at, group]) => {
    const average = (key) => group.reduce((total, sample) => total + sample[key], 0) / group.length;
    return { at, download: average("download"), upload: average("upload") };
  });
  return rows.reverse();
}
