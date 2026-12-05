import { describe, expect, it } from 'vitest';
import { SEA_GROUPS } from '../domain/seaGroups';
import type { Sage } from '../domain/sage';
import { pickRoundTableSeats, ROUNDTABLE_SEAT_COUNT } from './roundtableSeats';

function makeSage(id: number, group: (typeof SEA_GROUPS)[number]): Sage {
  return {
    id,
    name: `智者${String(id)}`,
    title: '思想家',
    lifeLabel: '—',
    portraitUrl: `assets/portraits/sage-${String(id)}.webp`,
    welcome: '你好',
    questions: ['一', '二', '三'],
    status: 'online',
    seaGroup: group.key,
    characterType: group.type,
  };
}

describe('圆桌示例阵容', () => {
  it('八个 original 海各取目录里的第一位，濠梁圣哲不占席', () => {
    const sages = SEA_GROUPS.flatMap((group) => [makeSage(group.order * 10 + 1, group)]);

    const seats = pickRoundTableSeats(sages);

    expect(ROUNDTABLE_SEAT_COUNT).toBe(8);
    expect(seats).toHaveLength(8);
    expect(seats.map((sage) => sage.seaGroup)).toEqual(
      SEA_GROUPS.filter((group) => group.type === 'original').map((group) => group.key),
    );
  });

  it('目录缺某一海时只返回已有席位，不补别的海', () => {
    const origin = SEA_GROUPS[1];
    expect(origin).toBeDefined();
    if (origin === undefined) return;

    const seats = pickRoundTableSeats([makeSage(1, origin), makeSage(2, origin)]);

    expect(seats).toHaveLength(1);
    expect(seats[0]?.id).toBe(1);
  });
});
