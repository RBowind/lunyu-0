import { describe, expect, it } from 'vitest';
import type { Sage } from './sage';
import { pickSagesByIds } from './directory';

function makeSage(id: number, name: string): Sage {
  return {
    id,
    name,
    title: '思想家',
    lifeLabel: '前551 — 前479',
    portraitUrl: `assets/portraits/sage-${String(id)}.webp`,
    welcome: '你好',
    questions: ['一', '二', '三'],
    status: 'online',
    seaGroup: 'human_sages',
    characterType: 'human',
  };
}

describe('挑出圆桌席位的智者', () => {
  it('按给定顺序返回，跳过目录里没有的编号', () => {
    const sages = [makeSage(3, '孔子'), makeSage(1, '苏格拉底'), makeSage(4, '老子')];

    const picked = pickSagesByIds(sages, [4, 99, 3, 1]);

    expect(picked.map((sage) => sage.name)).toEqual(['老子', '孔子', '苏格拉底']);
  });

  it('编号重复时只返回与前一次相同的一处', () => {
    const sages = [makeSage(3, '孔子'), makeSage(4, '老子')];

    const picked = pickSagesByIds(sages, [3, 3]);

    expect(picked).toHaveLength(2);
    expect(picked[0]).toBe(picked[1]);
  });
});
