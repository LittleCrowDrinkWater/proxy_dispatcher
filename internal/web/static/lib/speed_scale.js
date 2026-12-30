const unitNames = ["KB/s", "MB/s", "GB/s"];
const multiples = [0.25, 0.5, 1, 2, 5, 10, 20, 50, 100, 200];
const maximumSteps = 4;

// 空闲时仍然以 8 KB/s 为上限，否则几个字节的波动会占满整张图
const quietPeak = 8 * 1024;

// speedScale 选出整齐的纵轴刻度，让最高点落在图内。
export function speedScale(peak) {
  const target = Math.max(peak, quietPeak);
  for (const [index, name] of unitNames.entries()) {
    const unit = 1024 ** (index + 1);
    for (const multiple of multiples) {
      const steps = Math.ceil(target / (multiple * unit));
      if (steps > maximumSteps) continue;
      const ticks = Array.from({ length: steps + 1 }, (_, position) => ({
        value: position * multiple * unit,
        label: position === 0 ? "0" : `${position * multiple} ${name}`,
      }));
      return { maximum: steps * multiple * unit, ticks };
    }
  }
  return { maximum: target, ticks: [{ value: 0, label: "0" }] };
}
