import type { MessageStatus } from './message';

export type AckEvent = {
  readonly type: 'ack';
  readonly roundId: string;
  readonly seq: number;
  readonly userMessageId: string;
};

export type SeatAssignment = {
  readonly seat: number;
  readonly sageId: number;
};

export type SeatsEvent = {
  readonly type: 'seats';
  readonly seats: readonly SeatAssignment[];
};

export type SeatStartEvent = {
  readonly type: 'seat_start';
  readonly messageId: string;
  readonly seat: number;
  readonly sageId: number;
};

export type DeltaEvent = {
  readonly type: 'delta';
  readonly messageId: string;
  readonly text: string;
};

export type SeatDoneEvent = {
  readonly type: 'seat_done';
  readonly messageId: string;
  readonly status: MessageStatus;
  readonly firstTextAt: string | null;
};

export type RoundSettledEvent = {
  readonly type: 'round_settled';
  readonly roundId: string;
  readonly status: 'settled' | 'halted';
  readonly chargedCount: number;
  // 轮末余额；游客没有余额，留空。
  readonly balanceFish: number | null;
};

export type FailureEvent = {
  readonly type: 'error';
  readonly code: string;
  readonly message: string;
};

export type StreamEvent =
  | AckEvent
  | SeatsEvent
  | SeatStartEvent
  | DeltaEvent
  | SeatDoneEvent
  | RoundSettledEvent
  | FailureEvent;
