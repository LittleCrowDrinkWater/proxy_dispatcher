import { bytes } from "./format.js";

export const updateProblems = {
  update_self_built: "正在运行的是自行编译的版本，不能从 GitHub 更新。",
  update_unreachable: "打不开 GitHub，经过代理和直连都试过了，请稍后再试。",
  update_no_release: "GitHub 上还没有公开发布的版本。",
  update_not_newer: "已经是最新版本了。",
  update_damaged: "下载的文件不完整或者不是要的版本，没有使用它，请再试一次。",
  update_folder: "不能在程序所在的文件夹里写入，请把整个文件夹移到别处，例如「文档」。",
  update_incompatible: "新版本不能使用现在的设置，没有更新。",
  update_replacement: "新版本没有换上或者启动不了，继续使用原来的版本。",
};

export const isUpdating = (update) => update.stage !== "idle";

export function describeProgress({ stage, version, received, total }) {
  if (stage === "checking") return `正在检查 ${version}，现在的代理不受影响。`;
  if (stage === "replacing") return `正在换上 ${version}，代理会中断十几秒，完成后页面会自动刷新。`;
  const size = total > 0 ? `${bytes(received)} / ${bytes(total)}` : bytes(received);
  return `正在下载 ${version}：${size}，现在的代理不受影响。`;
}

export function describeFailure({ problem, version }) {
  return problem ? `更新到 ${version} 没有成功。${updateProblems[problem] ?? "原因在「记录」页的运行日志里。"}` : "";
}
