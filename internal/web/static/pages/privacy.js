import { html, useState } from "../vendor/htm_preact.js";
import { BrowserProtection } from "../components/browser_protection.js";
import { Icon } from "../components/icons.js";
import { PageHead } from "../components/page_head.js";
import { Mark } from "../components/state_mark.js";
import { checkPrivacy, describeAddresses } from "../lib/api.js";
import { clock } from "../lib/format.js";
import { useData } from "../lib/polling.js";
import { describeDNS, describeExit, describeLocation, describeTimeZone, describeWebRTC } from "../lib/privacy.js";
import { collectAddresses, hasMicrophone, withMicrophone } from "../lib/web_rtc.js";

// 切换到别的页面再回来时，上次的结果还在
let remembered = null;

export function PrivacyPage({ isConnected }) {
  const { data: protection, refresh } = useData("api/browser_protection", 5000);
  const [result, setResult] = useState(remembered);
  const [isRunning, setIsRunning] = useState(false);
  const [problem, setProblem] = useState("");
  const run = async (holdsMicrophone) => {
    setIsRunning(true);
    setProblem("");
    const [{ report, problem: failure }, addresses, canUseMicrophone] = await Promise.all([checkPrivacy(), collectAddresses(), holdsMicrophone || hasMicrophone()]);
    const { regions, problem: reason } = addresses?.length ? await describeAddresses(addresses) : { regions: addresses, problem: "" };
    setIsRunning(false);
    setProblem(failure || reason);
    if (failure || reason) return;
    remembered = { report, regions, canUseMicrophone, checkedAt: new Date() };
    setResult(remembered);
  };
  const runWithMicrophone = async () => {
    const reason = await withMicrophone(() => run(true));
    if (reason) setProblem(reason);
  };
  return html`
    <${PageHead} title="隐私" summary="看看网站现在能知道你的哪些信息。">
      <button type="button" class="button button_main" disabled=${isRunning || !isConnected} onClick=${() => run(false)}><${Icon} name="refresh" />${isRunning ? "正在检查…" : result ? "重新检查" : "开始检查"}</button>
    <//>
    ${problem && html`<p class="notice" role="alert"><${Mark} tone="warning" />${problem}</p>`}
    <section class="card" aria-labelledby="exposure_title">
      <h2 id="exposure_title">网站能看到的</h2>
      <ul class="exposures" aria-busy=${isRunning}>
        ${describeAll(result).map((item) => html`<${Exposure} key=${item.title} ...${item} />`)}
      </ul>
      ${result?.regions && !result.canUseMicrophone && html`
        <p class="card_note"><button type="button" class="button" disabled=${isRunning || !isConnected} onClick=${runWithMicrophone}>允许麦克风后再测一次</button> <span class="muted">浏览器会请你允许，测完马上关闭，不会录音。</span></p>`}
      <p class="muted card_note">${result ? `${clock(result.checkedAt)} 检查。` : ""}检查时会访问 Cloudflare、Google 和 Akamai 的公共服务器，结果只留在这个页面里。</p>
    </section>
    <${BrowserProtection} state=${protection?.state} refresh=${refresh} />
    <section class="card" aria-labelledby="limits_title">
      <h2 id="limits_title">代理管不到的</h2>
      <p class="card_note">代理只能隐藏 IP。登录的账号、Cookie，以及语言、屏幕和字体这些浏览器特征，网站照样能看到。想和平时的身份分开，最有效的是另建一个浏览器用户，并且不登录平时的账号。</p>
    </section>`;
}

function describeAll(result) {
  const titles = ["IP 地址", "域名查询", "网页通话（WebRTC）", "时区", "Windows 定位"];
  if (!result) return titles.map((title) => ({ title, tone: "idle", text: "没有检查", note: "" }));
  const { report, regions, canUseMicrophone, checkedAt } = result;
  const described = [
    describeExit(report),
    { ...describeDNS(report), action: report.dns_route === "direct" && { href: "#/settings", title: "去设置里打开" } },
    describeWebRTC(regions, report.region, canUseMicrophone),
    describeTimeZone(Intl.DateTimeFormat().resolvedOptions().timeZone, report.region, checkedAt),
    describeLocation(report.location),
  ];
  const withTitles = described.map((item, index) => item && { title: titles[index], ...item });
  if (report.location === "on") withTitles.at(-1).action = { href: "ms-settings:privacy-location", title: "打开 Windows 的定位设置" };
  return withTitles.filter(Boolean);
}

function Exposure({ title, tone, text, note, action }) {
  return html`
    <li>
      <${Mark} tone=${tone} />
      <span class="exposure_title">${title}</span>
      <div><p>${text}</p>${note && html`<p class="muted">${note}</p>`}${action && html`<a href=${action.href}>${action.title}</a>`}</div>
    </li>`;
}
