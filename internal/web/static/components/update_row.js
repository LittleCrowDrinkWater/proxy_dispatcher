import { html, useEffect, useState } from "../vendor/htm_preact.js";
import { findLatestRelease, startUpdate } from "../lib/api.js";
import { describeVersion } from "../lib/program.js";
import { describeFailure, describeProgress, isUpdating, updateProblems } from "../lib/update.js";
import { Dialog } from "./dialog.js";
import { Setting } from "./setting.js";

// UpdateRow 从 GitHub 更新本程序。只在用户点了之后才访问 GitHub
export function UpdateRow({ program, refresh, isRestarting, onReplacing }) {
  const { version, is_updatable: isUpdatable, update } = program;
  const [isLooking, setIsLooking] = useState(false);
  const [release, setRelease] = useState(null);
  const [problem, setProblem] = useState("");
  const [isAsking, setIsAsking] = useState(false);
  const isBusy = isLooking || isRestarting || isUpdating(update);
  useEffect(() => {
    if (update.stage === "replacing") onReplacing();
  }, [update.stage]);
  const look = async () => {
    setIsLooking(true);
    const { release: latest, problem: reason } = await findLatestRelease();
    setProblem(reason);
    setRelease(latest);
    setIsLooking(false);
  };
  const begin = async () => {
    setIsAsking(false);
    setProblem(await startUpdate(release.version));
    setRelease(null);
    await refresh();
  };
  const note = isUpdatable ? `正在运行的版本：${describeVersion(version)}。` : `正在运行的版本：${describeVersion(version)}。${updateProblems.update_self_built}`;
  const failure = problem || (isUpdating(update) ? "" : describeFailure(update));
  return html`
    <${Setting} name="update" title="更新" note=${note}>
      ${isUpdatable && html`<button type="button" id="update" class="button" aria-describedby="update_note" disabled=${isBusy} onClick=${look}>${isLooking ? "正在查询…" : "检查更新"}</button>`}
    <//>
    ${isUpdating(update) && html`<p role="status">${describeProgress(update)}</p>`}
    ${release && !release.is_newer && html`<p role="status">已经是最新版本了。</p>`}
    ${release?.is_newer && html`
      <div class="update_offer" role="status">
        <span>有新版本 ${release.version}。</span>
        <a href=${release.address} target="_blank" rel="noreferrer">看看有什么变化</a>
        <button type="button" class="button button_main" aria-haspopup="dialog" disabled=${isBusy} onClick=${() => setIsAsking(true)}>更新…</button>
      </div>`}
    ${failure && html`<p role="alert" title=${problem ? "" : update.reason}>${failure}</p>`}
    ${isAsking && html`<${UpdateDialog} version=${release.version} onConfirm=${begin} onClose=${() => setIsAsking(false)} />`}`;
}

function UpdateDialog({ version, onConfirm, onClose }) {
  const actions = html`
    <button type="button" class="button button_main" onClick=${onConfirm}>更新</button>
    <button type="button" class="button button_quiet" onClick=${onClose}>取消</button>`;
  return html`
    <${Dialog} title=${`更新到 ${version}？`} onClose=${onClose} actions=${actions}>
      <p>先下载约 30 MB 并检查，这期间代理照常使用。换上新版本时会中断十几秒，现有的连接会断开。</p>
      <p class="muted">来源、服务、规则和设置都会保留。新版本启动不了时，自动换回现在的版本。用 TUN 的话，可能要重新授权一次。</p>
    <//>`;
}
