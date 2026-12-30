import { html } from "../vendor/htm_preact.js";
import { Dialog } from "./dialog.js";
import { OutletPicker } from "./outlet_picker.js";

export function OutletDialog({ service, snapshot, refresh, onClose }) {
  return html`
    <${Dialog} title=${`${service.name} 使用哪个出口`} isWide=${true} onClose=${onClose}>
      <div class="outlet_choice"><${OutletPicker} snapshot=${snapshot} service=${service} refresh=${refresh} hasFocus=${true} onChosen=${onClose} /></div>
    <//>`;
}
