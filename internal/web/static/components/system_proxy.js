import { html } from "../vendor/htm_preact.js";
import { setSystemProxy } from "../lib/api.js";
import { describeSystemProxy } from "../lib/summary.js";
import { SwitchCard } from "./switch_card.js";

export function SystemProxy({ snapshot, isConnected, refresh }) {
  const proxy = snapshot?.system_proxy;
  if (!proxy || proxy.state === "unavailable") return null;
  const keep = (change, isDisabled) =>
    proxy.state === "replaced" && html`<button type="button" class="button button_quiet" disabled=${isDisabled} onClick=${() => change(false)}>保持现状</button>`;
  return html`
    <${SwitchCard} name="system_proxy" title="系统代理" isOn=${proxy.state === "on"} isLocked=${!isConnected || snapshot.phase === "starting"}
      describe=${() => describeSystemProxy(proxy)} apply=${setSystemProxy} refresh=${refresh} extra=${keep} />`;
}
