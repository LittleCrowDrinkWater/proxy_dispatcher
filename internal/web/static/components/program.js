import { html, useEffect, useState } from "../vendor/htm_preact.js";
import { exitProgram, setAutostart } from "../lib/api.js";
import { useData } from "../lib/polling.js";
import { describeAutostart } from "../lib/program.js";
import { isUpdating } from "../lib/update.js";
import { Dialog } from "./dialog.js";
import { Setting } from "./setting.js";
import { UpdateRow } from "./update_row.js";

// Program 是关于程序自己的设置，点了就生效，不需要保存
export function Program({ isRestarting, onRestart }) {
  const [interval, setInterval] = useState(5000);
  const { data, refresh } = useData("api/program", interval, !isRestarting);
  const [isBusy, setIsBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [isExiting, setIsExiting] = useState(false);
  const isBeingUpdated = Boolean(data && isUpdating(data.update));
  // 更新时要及时看到进度，换上新版本之前的那一步只有一两秒
  useEffect(() => setInterval(isBeingUpdated ? 500 : 5000), [isBeingUpdated]);
  if (!data) return null;
  const { autostart } = data;
  const isOn = autostart.state === "on";
  const toggle = async () => {
    setIsBusy(true);
    setProblem(await setAutostart(!isOn));
    await refresh();
    setIsBusy(false);
  };
  return html`
    <section class="card" aria-labelledby="program_title">
      <h2 id="program_title">程序</h2>
      ${autostart.state !== "unsupported" && html`
        <${Setting} name="autostart" title="开机启动" note=${describeAutostart(autostart)}>
          <button type="button" id="autostart" role="switch" class="switch" aria-checked=${isOn} aria-describedby="autostart_note" disabled=${isBusy || isRestarting} onClick=${toggle}></button>
        <//>`}
      ${problem && html`<p role="alert">${problem}</p>`}
      <${UpdateRow} program=${data} refresh=${refresh} isRestarting=${isRestarting} onReplacing=${() => onRestart(Number(location.port))} />
      <${Setting} name="exit" title="退出程序" note="代理会停止，系统代理和 TUN 恢复原样。">
        <button type="button" id="exit" class="button" aria-haspopup="dialog" aria-describedby="exit_note" disabled=${isRestarting} onClick=${() => setIsExiting(true)}>退出…</button>
      <//>
      ${isExiting && html`<${ExitDialog} onClose=${() => setIsExiting(false)} />`}
    </section>`;
}

function ExitDialog({ onClose }) {
  const [stage, setStage] = useState("asking");
  const [problem, setProblem] = useState("");
  const exit = async () => {
    setStage("leaving");
    const reason = await exitProgram();
    setProblem(reason);
    setStage(reason ? "asking" : "left");
  };
  if (stage === "left") {
    return html`
      <${Dialog} title="程序已经退出" onClose=${onClose} actions=${html`<button type="button" class="button" onClick=${onClose}>知道了</button>`}>
        <p>可以关闭这个页面了。需要时再启动 proxy_dispatcher，页面会重新打开。</p>
        <p class="muted">由其他工具负责启动的话，它可能会马上再启动一次。</p>
      <//>`;
  }
  const actions = html`
    <button type="button" class="button button_main" disabled=${stage === "leaving"} onClick=${exit}>${stage === "leaving" ? "正在退出…" : "退出"}</button>
    <button type="button" class="button button_quiet" disabled=${stage === "leaving"} onClick=${onClose}>取消</button>
    ${problem && html`<p role="alert">${problem}</p>`}`;
  return html`
    <${Dialog} title="退出程序？" onClose=${onClose} actions=${actions}>
      <p>代理会停止，现有的连接会断开。系统代理恢复成原来的设置，TUN 也会关闭。</p>
    <//>`;
}
