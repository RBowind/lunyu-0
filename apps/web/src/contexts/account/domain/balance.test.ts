import { describe, expect, it } from 'vitest';
import { formatFish } from './balance';

describe('鱼元余额的展示格式', () => {
  it('四位以上用千分位分隔', () => {
    expect(formatFish(10000)).toBe('10,000');
  });

  it('不足四位原样显示', () => {
    expect(formatFish(0)).toBe('0');
    expect(formatFish(960)).toBe('960');
  });
});
