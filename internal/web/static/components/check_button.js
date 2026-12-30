import { html, useState } from "../vendor/htm_preact.js";
import { checkNow } from "../lib/api.js";
import { Icon } from "./icons.js";

export function CheckButton({ snapshot, refresh }) {
  const [requestedAt, setRequestedAt] = useState(0);
  const [problem, setProblem] = useState("");
  const isChecking = requestedAt > 0 && !(Date.parse(snapshot?.updated_at) > requestedAt);
  const check = async () => {
    setRequestedAt(Date.now());
    const reason = await checkNow();
    setProblem(reason);
    if (reason) setRequestedAt(0);
    await refresh();
  };
  return html`
    ${problem && html`<span role="alert">${problem}</span>`}
    <button type="button" class="button" disabled=${isChecking || snapshot?.phase !== "running"} onClick=${check}>
      <${Icon} name="refresh" />${isChecking ? "检测中…" : "立即检测"}
    </button>`;
}
