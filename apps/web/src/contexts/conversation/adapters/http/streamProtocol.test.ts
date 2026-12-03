import { describe, expect, it } from 'vitest';
import { ConversationError } from '../../app/conversation';
import { parseStreamEvent } from './streamProtocol';

describe('事件流契约校验', () => {
  it('解析 ack、seats、seat_start、delta、seat_done、round_settled 与 error', () => {
    expect(
      parseStreamEvent({ event: 'ack', data: '{"roundId":"r1","seq":1,"userMessageId":"m1"}' }),
    ).toEqual({ type: 'ack', roundId: 'r1', seq: 1, userMessageId: 'm1' });
    expect(parseStreamEvent({ event: 'delta', data: '{"messageId":"m2","text":"你"}' })).toEqual({
      type: 'delta',
      messageId: 'm2',
      text: '你',
    });
    expect(
      parseStreamEvent({
        event: 'seat_done',
        data: '{"messageId":"m2","status":"done","firstTextAt":"2026-12-02T10:00:00Z"}',
      }),
    ).toMatchObject({ type: 'seat_done', status: 'done' });
    expect(
      parseStreamEvent({
        event: 'round_settled',
        data: '{"roundId":"r1","status":"settled","chargedCount":2,"balanceFish":9920}',
      }),
    ).toMatchObject({
      type: 'round_settled',
      status: 'settled',
      chargedCount: 2,
      balanceFish: 9920,
    });
    expect(
      parseStreamEvent({
        event: 'round_settled',
        data: '{"roundId":"r1","status":"halted","chargedCount":1,"balanceFish":null}',
      }),
    ).toMatchObject({
      type: 'round_settled',
      status: 'halted',
      chargedCount: 1,
      balanceFish: null,
    });
    expect(
      parseStreamEvent({
        event: 'round_paused',
        data: '{"roundId":"r1","messageId":"m2"}',
      }),
    ).toEqual({ type: 'round_paused', roundId: 'r1', messageId: 'm2' });
    expect(
      parseStreamEvent({ event: 'error', data: '{"code":"UPSTREAM_FAILED","message":"断了"}' }),
    ).toEqual({ type: 'error', code: 'UPSTREAM_FAILED', message: '断了' });
  });

  it('解析阵容与逐位开始事件', () => {
    expect(
      parseStreamEvent({
        event: 'seats',
        data: '{"seats":[{"seat":1,"sageId":3},{"seat":2,"sageId":4}]}',
      }),
    ).toEqual({
      type: 'seats',
      seats: [
        { seat: 1, sageId: 3 },
        { seat: 2, sageId: 4 },
      ],
    });
    expect(
      parseStreamEvent({
        event: 'seat_start',
        data: '{"seat":2,"sageId":4,"messageId":"m3"}',
      }),
    ).toEqual({ type: 'seat_start', seat: 2, sageId: 4, messageId: 'm3' });
  });

  it('未知事件被忽略，方便以后加事件', () => {
    expect(
      parseStreamEvent({ event: 'heartbeat', data: '{"at":"2026-12-02T10:00:00Z"}' }),
    ).toBeNull();
  });

  it('round_paused 缺少标识时判为响应不符合契约', () => {
    expect(() => parseStreamEvent({ event: 'round_paused', data: '{"roundId":"r1"}' })).toThrow(
      ConversationError,
    );
  });

  it('数据不是 JSON 时判为响应不符合契约', () => {
    expect(() => parseStreamEvent({ event: 'delta', data: '不是 JSON' })).toThrow(
      ConversationError,
    );
  });

  it('事件字段缺失时判为响应不符合契约', () => {
    expect(() => parseStreamEvent({ event: 'delta', data: '{"text":"你"}' })).toThrow(
      ConversationError,
    );
  });
});
