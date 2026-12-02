import type { Sage } from './sage';

export function pickSagesByIds(sages: readonly Sage[], ids: readonly number[]): readonly Sage[] {
  const byId = new Map(sages.map((sage) => [sage.id, sage] as const));

  const picked: Sage[] = [];
  for (const id of ids) {
    const sage = byId.get(id);
    if (sage !== undefined) picked.push(sage);
  }
  return picked;
}
