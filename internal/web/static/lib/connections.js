import { useRef, useState } from "../vendor/htm_preact.js";
import { read } from "./api.js";
import { usePolling } from "./polling.js";

// mihomo 只提供每条连接的累计流量，速度要用前后两次的差值计算
export function withSpeeds(connections, previous, now) {
  const seconds = (now - previous.at) / 1000;
  return connections.map((connection) => {
    const before = previous.totals.get(connection.id) ?? { upload: 0, download: 0 };
    // 第一次读取时不知道之前的流量是什么时候产生的
    const isMeasurable = previous.at > 0 && seconds > 0;
    return {
      ...connection,
      upload_speed: isMeasurable ? (connection.upload - before.upload) / seconds : 0,
      download_speed: isMeasurable ? (connection.download - before.download) / seconds : 0,
    };
  });
}

export function useConnections(interval, isActive = true) {
  const [connections, setConnections] = useState(null);
  const previous = useRef({ at: 0, totals: new Map() });
  const accept = (latest) => {
    const now = Date.now();
    setConnections(withSpeeds(latest, previous.current, now));
    previous.current = { at: now, totals: new Map(latest.map((connection) => [connection.id, connection])) };
  };
  return { connections, ...usePolling(() => read("api/connections"), accept, interval, isActive) };
}

export function summarizeByService(connections) {
  const summaries = new Map();
  for (const { service, download_speed: download, upload_speed: upload } of connections ?? []) {
    const summary = summaries.get(service) ?? { count: 0, download: 0, upload: 0 };
    summaries.set(service, { count: summary.count + 1, download: summary.download + download, upload: summary.upload + upload });
  }
  return summaries;
}
