import { html } from "../vendor/htm_preact.js";
import { clock } from "../lib/format.js";
import { describeEvent } from "../lib/labels.js";
import { Mark } from "./state_mark.js";

export function EventList({ events }) {
  if (events.length === 0) return html`<p class="empty">还没有记录。</p>`;
  return html`
    <ol class="events">
      ${events.map((event) => {
        const { tone, text, note } = describeEvent(event);
        return html`
          <li key=${`${event.at} ${event.service} ${event.kind}`}>
            <time class="muted">${clock(event.at)}</time><${Mark} tone=${tone} />
            <span>${text}${note && html`<span class="muted event_note">${note}</span>`}</span>
          </li>`;
      })}
    </ol>`;
}
