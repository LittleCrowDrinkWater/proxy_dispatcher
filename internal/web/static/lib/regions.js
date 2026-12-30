const titles = new Intl.DisplayNames(["zh-CN"], { type: "region", style: "short", fallback: "none" });

export function countryTitle(code) {
  return /^[A-Z]{2}$/.test(code) ? titles.of(code) ?? code : code;
}
