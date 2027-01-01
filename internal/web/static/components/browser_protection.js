import { html } from "../vendor/htm_preact.js";
import { setBrowserProtection } from "../lib/api.js";
import { describeProtection } from "../lib/privacy.js";
import { SwitchCard } from "./switch_card.js";

export function BrowserProtection({ state, refresh }) {
  if (!state || state === "unsupported") return null;
  return html`
    <${SwitchCard} name="browser_protection" title="禁止浏览器绕过代理" isOn=${state === "on"} isLocked=${state === "managed"}
      describe=${(isAsking) => describeProtection(state, isAsking)} apply=${setBrowserProtection} refresh=${refresh} />`;
}
