import { html, render, useEffect, useRef, useState } from "./vendor/htm_preact.js";
import { Sidebar } from "./components/sidebar.js";
import { Mark } from "./components/state_mark.js";
import { useData } from "./lib/polling.js";
import { useRestart } from "./lib/restart.js";
import { collectNotices } from "./lib/summary.js";
import { ConnectionsPage } from "./pages/connections.js";
import { OutletsPage } from "./pages/outlets.js";
import { OverviewPage } from "./pages/overview.js";
import { PrivacyPage } from "./pages/privacy.js";
import { RecordsPage } from "./pages/records.js";
import { RulesPage } from "./pages/rules.js";
import { SettingsPage } from "./pages/settings.js";

const pages = [
  ["overview", "概览", OverviewPage],
  ["outlets", "出口", OutletsPage],
  ["connections", "连接", ConnectionsPage],
  ["rules", "规则", RulesPage],
  ["privacy", "隐私", PrivacyPage],
  ["records", "记录", RecordsPage],
  ["settings", "设置", SettingsPage],
];

function App() {
  const { page, parameter } = useRoute();
  const { data: snapshot, isFailing, refresh } = useData("api/status", 2000);
  const { data: traffic } = useData("api/traffic", 1000);
  const { isRestarting, begin } = useRestart(snapshot, !isFailing);
  useReloadAfterUpdate(snapshot?.version);
  const [name, title, Page] = pages.find(([candidate]) => candidate === page) ?? pages[0];
  useEffect(() => {
    document.title = `${title} · 代理调度`;
    scrollTo(0, 0);
  }, [title]);
  return html`
    <${Sidebar} pages=${pages} page=${name} snapshot=${snapshot} isConnected=${!isFailing} isRestarting=${isRestarting} traffic=${traffic} />
    <main class=${isFailing ? "stale" : ""}>
      ${collectNotices(snapshot, !isFailing, isRestarting).map(([tone, text]) => html`<p key=${text} class="notice" role="alert"><${Mark} tone=${tone} />${text}</p>`)}
      <${Page} key=${name} snapshot=${snapshot} isConnected=${!isFailing} traffic=${traffic} parameter=${parameter} refresh=${refresh} isRestarting=${isRestarting} onRestart=${begin} />
    </main>`;
}

// 程序更新之后，已经打开的页面还在使用旧版本的脚本
function useReloadAfterUpdate(version) {
  const loaded = useRef("");
  useEffect(() => {
    if (!version) return;
    if (loaded.current && loaded.current !== version) location.reload();
    loaded.current = version;
  }, [version]);
}

function useRoute() {
  const [route, setRoute] = useState(parseRoute());
  useEffect(() => {
    const update = () => setRoute(parseRoute());
    addEventListener("hashchange", update);
    // 开始监听之前，地址可能已经变了
    update();
    return () => removeEventListener("hashchange", update);
  }, []);
  return route;
}

// 地址形如 #/outlets/global
function parseRoute() {
  const [, page = "", parameter = ""] = location.hash.split("/");
  try {
    return { page, parameter: decodeURIComponent(parameter) };
  } catch {
    return { page, parameter: "" };
  }
}

render(html`<${App} />`, document.getElementById("root"));
