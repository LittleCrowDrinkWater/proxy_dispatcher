const storageKey = "theme";

export const themes = [["system", "跟随系统"], ["light", "浅色"], ["dark", "深色"]];

export function currentTheme() {
  return document.documentElement.dataset.theme ?? "system";
}

export function applyTheme(theme) {
  document.documentElement.dataset.theme = theme;
  try {
    localStorage.setItem(storageKey, theme);
  } catch {
    // 浏览器禁止存储时，只在这次打开期间有效
  }
}
