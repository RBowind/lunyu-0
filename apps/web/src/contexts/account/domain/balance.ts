const fishFormatter = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 0 });

export function formatFish(fish: number): string {
  return fishFormatter.format(fish);
}
