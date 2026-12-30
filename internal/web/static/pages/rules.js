import { html } from "../vendor/htm_preact.js";
import { PageHead } from "../components/page_head.js";
import { RuleEditor } from "../components/rule_editor.js";
import { elapsed } from "../lib/format.js";
import { describeRule } from "../lib/labels.js";
import { displayName, indexOutlets } from "../lib/outlets.js";
import { useData } from "../lib/polling.js";

export function RulesPage({ snapshot }) {
  const { data: rules, refresh: refreshRules } = useData("api/rules", 3000);
  const { data: pageRules, refresh: refreshPageRules } = useData("api/page_rules", 3000);
  const outlets = indexOutlets(snapshot);
  const services = new Map((snapshot?.services ?? []).map((service) => [service.name, service]));
  const currentOutlet = (name) => {
    const current = services.get(name)?.current;
    return current ? `现在用「${displayName(outlets.get(current), current)}」` : "没有出口，正在拒绝请求";
  };
  return html`
    <${PageHead} title="规则" summary="决定每个网站、程序走哪个服务，或者直连、屏蔽。" />
    ${pageRules && html`<${RuleEditor} rules=${pageRules} services=${snapshot?.services} refresh=${() => Promise.all([refreshRules(), refreshPageRules()])} />`}
    <div>
      <h2>全部规则的匹配顺序</h2>
      <p class="muted">从上到下匹配，命中第一条就停止。config.yaml 里的规则修改后要重启才生效。</p>
    </div>
    ${!rules ? html`<p class="card empty">正在读取…</p>` : html`
      <div class="table_frame">
        <table class="rules">
          <thead><tr><th scope="col" class="number">顺序</th><th scope="col">哪些流量</th><th scope="col">走哪里</th><th scope="col" class="number">命中次数</th><th scope="col" class="number">上次命中</th></tr></thead>
          <tbody>
            ${rules.map((rule, index) => {
              const { text, note } = describeRule(rule.kind, rule.value, rule.count);
              return html`
                <tr key=${`${rule.kind} ${rule.value} ${rule.service} ${rule.is_blocked}`}>
                  <td class="number muted">${index + 1}</td>
                  <td><span class="main_line">${text}</span>${note && html`<span class="muted">${note}</span>`}</td>
                  <td>${rule.service ? html`<span class="main_line">${rule.service}</span><span class="muted">${currentOutlet(rule.service)}</span>` : html`<span class="main_line">${rule.is_blocked ? "屏蔽" : "直连"}</span><span class="muted">固定，不受切换影响</span>`}</td>
                  <td class="number">${rule.hit_count.toLocaleString("zh-CN")}</td>
                  <td class="number">${rule.last_hit_at ? `${elapsed(rule.last_hit_at)}前` : "—"}</td>
                </tr>`;
            })}
          </tbody>
        </table>
      </div>`}
    <p class="muted">命中次数从内核启动时算起，不含检测出口的请求。</p>`;
}
