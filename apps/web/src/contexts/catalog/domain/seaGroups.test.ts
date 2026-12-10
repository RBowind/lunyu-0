/// <reference types="node" />

import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import type { Sage } from './sage';
import { groupSagesBySea, SEA_GROUPS, SEA_GROUP_NUMERALS } from './seaGroups';

function makeSage(id: number, seaGroup: Sage['seaGroup']): Sage {
  return {
    id,
    name: `智者${String(id)}`,
    title: '思想家',
    lifeLabel: '—',
    portraitUrl: `assets/portraits/sage-${String(id)}.webp`,
    welcome: '你好',
    questions: ['一', '二', '三'],
    status: 'online',
    seaGroup,
    characterType: seaGroup === 'human_sages' ? 'human' : 'original',
  };
}

describe('九组海域元数据', () => {
  it('与 packages/contracts/sea-groups.json 逐字段一致', () => {
    const contract = JSON.parse(
      readFileSync(resolve(process.cwd(), '../../packages/contracts/sea-groups.json'), 'utf8'),
    ) as unknown;

    expect(SEA_GROUPS).toEqual(contract);
    expect(SEA_GROUPS.map((group) => group.order)).toEqual([0, 1, 2, 3, 4, 5, 6, 7, 8]);
    expect(SEA_GROUP_NUMERALS).toEqual(['零', '一', '二', '三', '四', '五', '六', '七', '八']);
  });

  it('契约：54 位智者分九组，每组 6 位', () => {
    const sages = JSON.parse(
      readFileSync(resolve(process.cwd(), '../../packages/contracts/sages.json'), 'utf8'),
    ) as Array<{ seaGroup: string }>;
    const groups = JSON.parse(
      readFileSync(resolve(process.cwd(), '../../packages/contracts/sea-groups.json'), 'utf8'),
    ) as Array<{ key: string; type: string; seats: number }>;

    expect(sages).toHaveLength(54);
    expect(groups).toHaveLength(9);
    expect(groups.filter((group) => group.type === 'original')).toHaveLength(8);
    for (const group of groups) expect(group.seats).toBe(6);

    const counts = new Map<string, number>();
    for (const sage of sages) {
      counts.set(sage.seaGroup, (counts.get(sage.seaGroup) ?? 0) + 1);
    }
    for (const group of groups) expect(counts.get(group.key)).toBe(6);
  });

  it('按组序归位，空组仍保留', () => {
    const sections = groupSagesBySea([makeSage(1, 'future'), makeSage(2, 'human_sages')]);

    expect(sections).toHaveLength(9);
    expect(sections[0]?.sages.map((sage) => sage.id)).toEqual([2]);
    expect(sections[8]?.sages.map((sage) => sage.id)).toEqual([1]);
    expect(sections[1]?.sages).toEqual([]);
  });
});
