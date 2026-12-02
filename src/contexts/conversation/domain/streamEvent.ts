import type { MessageStatus } from './message';

export type AckEvent = {
  readonly type: 'ack';
  readonly roundId: string;
  readonly seq: number;
  readonly userMessageId: string;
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
};

export type FailureEvent = {
  readonly type: 'error';
  readonly code: string;
  readonly message: string;
};

export type StreamEvent = AckEvent | DeltaEvent | SeatDoneEvent | RoundSettledEvent | FailureEvent;
