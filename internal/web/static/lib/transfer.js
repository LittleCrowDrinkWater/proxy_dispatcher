import { preferenceProblems } from "./preferences.js";
import { sourceProblems } from "./sources.js";

// 键是小时数，最长七天，由后端限制
export const validities = [[1, "1 小时"], [24, "24 小时"], [168, "7 天"]];

const formatPrefix = "proxy_dispatcher_configuration_";

export const transferProblems = {
  ...preferenceProblems,
  ...sourceProblems,
  transfer_invalid: "这个文件不能用：不是从本程序导出的，内容不完整，或者来自更新的版本。",
  transfer_expired: "这个文件已经过期，请在原来的电脑上重新导出。",
};

// 先在页面上看一遍，选错文件时不用等后端检查
export function readTransfer(text, now = new Date()) {
  let file;
  try {
    file = JSON.parse(text);
  } catch {
    return { problem: transferProblems.transfer_invalid };
  }
  if (!String(file?.format).startsWith(formatPrefix)) return { problem: transferProblems.transfer_invalid };
  if (!(new Date(file.expires_at) > now)) return { problem: transferProblems.transfer_expired };
  return { file, problem: "" };
}

export function transferFileName(exportedAt) {
  const pad = (value) => String(value).padStart(2, "0");
  const date = new Date(exportedAt);
  return `proxy_dispatcher_${date.getFullYear()}${pad(date.getMonth() + 1)}${pad(date.getDate())}_${pad(date.getHours())}${pad(date.getMinutes())}.json`;
}

export function momentOf(time) {
  return new Date(time).toLocaleString("zh-CN", { month: "long", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

// 导入之后还要用户自己处理的事，每项一句话
export function describeReport({ static_sources: staticSources, program_sources: programSources, backup_directory: backup }) {
  const parts = [];
  if (programSources.length > 0) parts.push(`${programSources.join("、")} 要先在这台电脑上打开对应的软件，需要登录的先登录，几分钟内会自动读到节点。`);
  if (staticSources.length > 0) parts.push(`${staticSources.join("、")} 的节点来自原来那台电脑上的文件，不会自动更新。有订阅地址的话，建议在概览页用地址再添加一次。`);
  if (backup) parts.push(`这台电脑原来的设置留在 ${backup}。`);
  return parts;
}
