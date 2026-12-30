import { html } from "../vendor/htm_preact.js";
import { setTun } from "../lib/api.js";
import { describeTun } from "../lib/summary.js";
import { SwitchCard } from "./switch_card.js";

export function Tun({ snapshot, isConnected, refresh }) {
  const tun = snapshot?.tun;
  if (!tun || tun.state === "unavailable") return null;
  // 等待期间开关显示为打开，这样用户可以取消
  const isOn = ["on", "starting", "waiting"].includes(tun.state);
  const isBlocked = !isOn && tun.other_adapter !== "";
  return html`
    <${SwitchCard} name="tun" title="TUN（接管全机流量）" isOn=${isOn} isLocked=${!isConnected || snapshot.phase === "starting" || isBlocked}
      describe=${(isAsking) => describeTun(tun, isAsking)} apply=${setTun} refresh=${refresh} />`;
}
