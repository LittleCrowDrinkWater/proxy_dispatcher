import { html, useState } from "../vendor/htm_preact.js";
import { countryTitle } from "../lib/regions.js";
import { groupByRegion, nodeUse, regionUse, uses, withNode, withRegion, withWholeSource } from "../lib/service_scope.js";
import { UseSelect } from "./use_select.js";

const useOptions = Object.entries(uses);

// 每行一个地区，每列一个来源。展开一行可以单独设置里面的节点
export function ScopeTable({ scope, sources, outlets, unsupportedRegions, isDisabled, onChange }) {
  const [opened, setOpened] = useState(null);
  const names = sources.map(({ name }) => name).filter((name) => scope.sources[name]);
  const nodes = outlets.filter((outlet) => names.includes(outlet.source));
  return html`
    <div class="scope_frame">
      <table class="scope">
        <thead>
          <tr>
            <th scope="col">地区</th>
            ${names.map((name) => html`
              <th key=${name} scope="col">
                <span class="source_name">${name}</span>
                <${UseSelect} label=${`${name} 的全部节点`} options=${[["", "全部设为…"], ...useOptions]} value="" isDisabled=${isDisabled} onChange=${(use) => use && onChange(withWholeSource(scope, name, use))} />
              </th>`)}
          </tr>
        </thead>
        <tbody>
          ${groupByRegion(nodes).map(([region, members]) => {
            const title = region ? countryTitle(region) : "其他地区";
            const isUnsupported = Boolean(unsupportedRegions?.includes(region));
            const isOpen = opened === region && members.length > 0;
            return html`
              <tr key=${region}>
                <td>
                  ${members.length > 0
                    ? html`<button type="button" class="expander" aria-expanded=${isOpen} onClick=${() => setOpened(isOpen ? null : region)}>${title}</button>`
                    : title}
                  ${region === "" && html`<span class="muted">认不出地区的，和以后新出现的地区</span>`}
                  ${isUnsupported && html`<span class="muted">Claude 不支持，不会使用</span>`}
                </td>
                ${names.map((name) => html`<td key=${name}><${RegionCell} title=${title} region=${region} name=${name} scope=${scope} members=${members} outlets=${outlets} isUnsupported=${isUnsupported} isDisabled=${isDisabled} onChange=${onChange} /></td>`)}
              </tr>
              ${isOpen && members.map((outlet) => html`
                <tr key=${outlet.name} class="scope_node">
                  <td>${outlet.label}</td>
                  ${names.map((name) => html`<td key=${name}>${name === outlet.source && html`<${NodeCell} outlet=${outlet} scope=${scope} isDisabled=${isDisabled || isUnsupported} onChange=${onChange} />`}</td>`)}
                </tr>`)}`;
          })}
        </tbody>
      </table>
    </div>`;
}

function RegionCell({ title, region, name, scope, members, outlets, isUnsupported, isDisabled, onChange }) {
  const own = members.filter((outlet) => outlet.source === name);
  if (own.length === 0 && region !== "") return html`<span class="muted">—</span>`;
  const source = scope.sources[name];
  const exceptions = own.filter(({ label }) => nodeUse(source, label) !== "" && nodeUse(source, label) !== regionUse(source, region)).length;
  return html`
    <${UseSelect} label=${`${name} 的${title}节点`} options=${useOptions} value=${isUnsupported ? "never" : regionUse(source, region)} isDisabled=${isDisabled || isUnsupported} onChange=${(use) => onChange(withRegion(scope, name, region, use, outlets))} />
    <span class="muted">${own.length} 个${exceptions > 0 && !isUnsupported && `，其中 ${exceptions} 个单独设置`}</span>`;
}

function NodeCell({ outlet, scope, isDisabled, onChange }) {
  const source = scope.sources[outlet.source];
  const inherited = `跟随地区（${uses[regionUse(source, outlet.region)]}）`;
  return html`<${UseSelect} label=${`节点 ${outlet.label}`} options=${[["", inherited], ...useOptions]} value=${nodeUse(source, outlet.label)} isDisabled=${isDisabled} onChange=${(use) => onChange(withNode(scope, outlet.source, outlet.label, use))} />`;
}
