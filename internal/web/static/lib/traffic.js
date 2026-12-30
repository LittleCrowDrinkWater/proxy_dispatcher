// 超过这个时间没有新的数据，说明内核没有运行或者正在重启
export const gapLimit = 3500;

export function currentRates(traffic) {
  const latest = traffic?.samples?.at(-1);
  if (!latest || Date.now() - Date.parse(latest.at) > gapLimit) return { upload: 0, download: 0 };
  return latest;
}
