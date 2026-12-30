import { useEffect, useState } from "../vendor/htm_preact.js";

const patience = 60000;
const retryInterval = 500;

// useRestart 在保存设置之后跟踪程序重新启动的过程。页面端口改变时，等新的地址能打开再跳过去。
export function useRestart(snapshot, isConnected) {
  const [former, setFormer] = useState("");
  const isStarted = snapshot && (snapshot.phase !== "starting" || snapshot.listen_port_conflict);
  const isDone = isConnected && isStarted && snapshot.started_at !== former;
  useEffect(() => {
    if (former === "") return undefined;
    if (isDone) {
      setFormer("");
      return undefined;
    }
    const timer = setTimeout(() => setFormer(""), patience);
    return () => clearTimeout(timer);
  }, [former, isDone]);
  const begin = (webPort) => {
    setFormer(snapshot?.started_at ?? "unknown");
    if (webPort !== Number(location.port)) followPage(webPort);
  };
  return { isRestarting: former !== "", begin };
}

async function followPage(port) {
  const address = `http://127.0.0.1:${port}/`;
  for (const deadline = Date.now() + patience; Date.now() < deadline;) {
    await new Promise((resolve) => setTimeout(resolve, retryInterval));
    try {
      // 不同端口之间看不到应答的内容，能连上就够了
      await fetch(`${address}icon.svg`, { mode: "no-cors", cache: "no-store" });
      location.replace(`${address}#/settings/moved`);
      return;
    } catch {
      // 还没有打开，稍后再试
    }
  }
}
