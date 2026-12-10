import { describe, expect, it } from 'vitest';
import type { Message, MessagePage } from '../domain/message';
import { mergeMessagePages } from './conversation';

function message(seq: number): Message {
  return {
    id: `m-${String(seq)}`,
    seq,
    role: 'user',
    sageId: null,
    content: `第${String(seq)}条`,
    status: 'done',
  };
}

function page(items: readonly Message[], hasMore: boolean, nextBefore: number | null): MessagePage {
  return { items, nextBefore, hasMore };
}

describe('历史页拼接', () => {
  it('按序号升序拼接两页，后取到的更早页排在前', () => {
    const latest = page([message(60), message(59), message(58)], true, 58);
    const earlier = page([message(57), message(56)], false, 56);

    const merged = mergeMessagePages([latest, earlier]);

    expect(merged.map((item) => item.seq)).toEqual([56, 57, 58, 59, 60]);
  });

  it('重叠的消息只保留一条', () => {
    const latest = page([message(5), message(4)], true, 4);
    const earlier = page([message(4), message(3)], false, 3);

    const merged = mergeMessagePages([latest, earlier]);

    expect(merged.map((item) => item.seq)).toEqual([3, 4, 5]);
    expect(new Set(merged.map((item) => item.id)).size).toBe(3);
  });
});
