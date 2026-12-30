// 必须在样式生效之前执行，否则手动选了深色时，页面会先闪一下浅色
try {
  document.documentElement.dataset.theme = localStorage.getItem("theme") ?? "system";
} catch {
  // 浏览器禁止存储时跟随系统
}
