export type Balance =
  { readonly kind: 'authed'; readonly fish: number } | { readonly kind: 'guest' };

const fishFormatter = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 0 });

export function formatFish(fish: number): string {
  return fishFormatter.format(fish);
}
