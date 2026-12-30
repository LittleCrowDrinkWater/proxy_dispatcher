import { html, useLayoutEffect, useRef, useState } from "../vendor/htm_preact.js";
import { clock, speed } from "../lib/format.js";
import { speedScale } from "../lib/speed_scale.js";
import { gapLimit } from "../lib/traffic.js";

const duration = 5 * 60 * 1000;
const height = 208;
const margin = { top: 10, right: 10, bottom: 26, left: 70 };
const series = [
  { key: "download", title: "下载" },
  { key: "upload", title: "上传" },
];

export function TrafficChart({ samples }) {
  const [frame, width] = useWidth();
  // 记录鼠标的位置而不是数据的序号，曲线向左移动时读数才会跟着更新
  const [pointer, setPointer] = useState(null);
  const plotWidth = Math.max(1, width - margin.left - margin.right);
  const plotHeight = height - margin.top - margin.bottom;
  const { points, start, end } = visiblePoints(samples);
  const peak = Math.max(0, ...points.flatMap((point) => [point.download, point.upload]));
  const scale = speedScale(peak);
  const xOf = (at) => margin.left + ((at - start) / duration) * plotWidth;
  const yOf = (value) => margin.top + plotHeight * (1 - value / scale.maximum);
  const hovered = pointer === null ? null : nearestPoint(points, start + ((pointer - margin.left) / plotWidth) * duration);

  const follow = (event) => setPointer(event.clientX - frame.current.getBoundingClientRect().left);
  const step = (event) => {
    const direction = { ArrowLeft: -1, ArrowRight: 1 }[event.key];
    if (!direction) return;
    event.preventDefault();
    const position = (pointer ?? margin.left + plotWidth) + direction * (plotWidth / 60);
    setPointer(Math.min(margin.left + plotWidth, Math.max(margin.left, position)));
  };

  return html`
    <div class="chart" ref=${frame} tabindex="0" role="group" aria-label="最近 5 分钟的速度，可以用左右方向键查看读数"
      onPointerMove=${follow} onPointerLeave=${() => setPointer(null)} onKeyDown=${step} onBlur=${() => setPointer(null)}>
      <svg width=${width} height=${height} aria-hidden="true">
        ${scale.ticks.map(({ value, label }) => html`
          <g key=${`speed ${label}`}>
            <line class="grid_line" x1=${margin.left} x2=${width - margin.right} y1=${yOf(value)} y2=${yOf(value)} />
            <text class="tick" x=${margin.left - 10} y=${yOf(value) + 4} text-anchor="end">${label}</text>
          </g>`)}
        ${wholeMinutes(start, end).map((at) => html`<text key=${`time ${at}`} class="tick" x=${xOf(at)} y=${height - 6} text-anchor="middle">${clock(at).slice(0, -3)}</text>`)}
        ${series.map(({ key }) => html`<path key=${`area ${key}`} class=${`area ${key}`} d=${areaPath(points, key, xOf, yOf)} />`)}
        ${series.map(({ key }) => html`<path key=${`line ${key}`} class=${`line ${key}`} d=${linePath(points, key, xOf, yOf)} />`)}
        ${hovered && html`
          <line class="crosshair" x1=${xOf(hovered.at)} x2=${xOf(hovered.at)} y1=${margin.top} y2=${margin.top + plotHeight} />
          ${series.map(({ key }) => html`<circle key=${`dot ${key}`} class=${`dot ${key}`} cx=${xOf(hovered.at)} cy=${yOf(hovered[key])} r="4.5" />`)}`}
      </svg>
      ${points.length === 0 && html`<p class="chart_empty muted">还没有流量数据。</p>`}
      ${hovered && html`<${Reading} point=${hovered} offset=${xOf(hovered.at)} width=${width} />`}
    </div>`;
}

function Reading({ point, offset, width }) {
  const isNearRight = offset > width - 190;
  const position = isNearRight ? { right: `${width - offset + 12}px` } : { left: `${offset + 12}px` };
  return html`
    <div class="reading" style=${position} aria-live="polite">
      <p class="muted">${clock(point.at)}</p>
      ${series.map(({ key, title }) => html`<p key=${key}><span class=${`line_key ${key}`}></span><strong>${speed(point[key])}</strong> <span class="muted">${title}</span></p>`)}
    </div>`;
}

function useWidth() {
  const frame = useRef(null);
  const [width, setWidth] = useState(0);
  useLayoutEffect(() => {
    const observer = new ResizeObserver(([entry]) => setWidth(Math.round(entry.contentRect.width)));
    observer.observe(frame.current);
    return () => observer.disconnect();
  }, []);
  return [frame, width];
}

function visiblePoints(samples) {
  const now = Date.now();
  const latest = samples.length > 0 ? Date.parse(samples.at(-1).at) : 0;
  // 数据正常更新时以最后一个点为右端，避免右侧留出空隙
  const end = now - latest < gapLimit ? latest : now;
  const start = end - duration;
  const points = samples.map((sample) => ({ at: Date.parse(sample.at), upload: sample.upload, download: sample.download })).filter((point) => point.at >= start);
  return { points, start, end };
}

function nearestPoint(points, at) {
  let nearest = null;
  for (const point of points) {
    if (!nearest || Math.abs(point.at - at) < Math.abs(nearest.at - at)) nearest = point;
  }
  return nearest;
}

function wholeMinutes(start, end) {
  const minute = 60 * 1000;
  const moments = [];
  for (let at = Math.ceil(start / minute) * minute; at <= end; at += minute) moments.push(at);
  return moments;
}

// 内核重启期间没有数据，线条在这里断开，不能连成一条直线
function splitAtGaps(points) {
  const runs = [];
  for (const point of points) {
    const run = runs.at(-1);
    if (run && point.at - run.at(-1).at < gapLimit) run.push(point);
    else runs.push([point]);
  }
  return runs;
}

function linePath(points, key, xOf, yOf) {
  return splitAtGaps(points).map((run) => `M${run.map((point) => `${xOf(point.at).toFixed(1)} ${yOf(point[key]).toFixed(1)}`).join("L")}`).join("");
}

function areaPath(points, key, xOf, yOf) {
  const base = yOf(0).toFixed(1);
  return splitAtGaps(points).map((run) => `${linePath(run, key, xOf, yOf)}L${xOf(run.at(-1).at).toFixed(1)} ${base}L${xOf(run[0].at).toFixed(1)} ${base}Z`).join("");
}
