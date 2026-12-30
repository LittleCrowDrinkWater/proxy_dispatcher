import { html, useState } from "../vendor/htm_preact.js";
import { CopyButton, Segments } from "./buttons.js";

const shells = [["powershell", "PowerShell"], ["cmd", "CMD"], ["bash", "Bash"]];

const commands = {
  powershell: (address) => `$env:HTTP_PROXY="${address}"; $env:HTTPS_PROXY="${address}"`,
  cmd: (address) => `set HTTP_PROXY=${address}&& set HTTPS_PROXY=${address}`,
  bash: (address) => `export http_proxy=${address} https_proxy=${address}`,
};

export function Entrance({ port }) {
  const [shell, setShell] = useState("powershell");
  const address = `127.0.0.1:${port}`;
  const command = commands[shell](`http://${address}`);
  return html`
    <section class="card" aria-labelledby="entrance_title">
      <div class="card_head"><h2 id="entrance_title">接入方式</h2></div>
      <p class="muted">没有打开 TUN 时，不跟随系统代理的程序要把代理设为这个地址。HTTP 和 SOCKS5 共用。</p>
      <div class="copy_row"><code class="entrance_address">${address}</code><${CopyButton} text=${address} /></div>
      <h3>在终端里使用</h3>
      <${Segments} label="终端类型" options=${shells} value=${shell} onChange=${setShell} />
      <div class="copy_row"><code>${command}</code><${CopyButton} key=${shell} text=${command} /></div>
      <p class="muted card_note">只对当前终端窗口有效。</p>
    </section>`;
}
