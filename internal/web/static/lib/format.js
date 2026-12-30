const units = ["B", "KB", "MB", "GB", "TB"];

// 最多保留三位有效数字，数字跳动时宽度变化小
export function bytes(amount) {
  let value = Math.max(0, amount);
  let unit = 0;
  while (value >= 999.5 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  const digits = unit === 0 || value >= 99.95 ? 0 : value >= 9.995 ? 1 : 2;
  return `${value.toFixed(digits)} ${units[unit]}`;
}

export function speed(amount) {
  return `${bytes(amount)}/s`;
}

export function elapsed(moment) {
  if (!moment) return "";
  const seconds = Math.max(0, Math.round((Date.now() - new Date(moment)) / 1000));
  if (seconds < 60) return `${seconds} 秒`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)} 分钟`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)} 小时 ${Math.floor((seconds % 3600) / 60)} 分钟`;
  return `${Math.floor(seconds / 86400)} 天`;
}

// 日志有上千行，toLocaleTimeString 太慢，这里直接拼接
export function clock(moment) {
  const date = new Date(moment);
  const time = [date.getHours(), date.getMinutes(), date.getSeconds()].map((part) => String(part).padStart(2, "0")).join(":");
  return isToday(date) ? time : `${date.getMonth() + 1}月${date.getDate()}日 ${time}`;
}

function isToday(date) {
  const today = new Date();
  return date.getDate() === today.getDate() && date.getMonth() === today.getMonth() && date.getFullYear() === today.getFullYear();
}
