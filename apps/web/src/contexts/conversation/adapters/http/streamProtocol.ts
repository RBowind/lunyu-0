import { z } from 'zod';
import { ConversationError } from '../../app/conversation';
import type { StreamEvent } from '../../domain/streamEvent';
import type { RawSseEvent } from './sse';

const messageStatusSchema = z.enum(['thinking', 'speaking', 'done', 'cut']);

const ackSchema = z.object({
  roundId: z.string().min(1),
  seq: z.number().int().nonnegative(),
  userMessageId: z.string().min(1),
});

const seatAssignmentSchema = z.object({
  seat: z.number().int().positive(),
  sageId: z.number().int().positive(),
});

const seatsSchema = z.object({
  seats: z.array(seatAssignmentSchema),
});

const seatStartSchema = z.object({
  messageId: z.string().min(1),
  seat: z.number().int().positive(),
  sageId: z.number().int().positive(),
});

const deltaSchema = z.object({
  messageId: z.string().min(1),
  text: z.string(),
});

const seatDoneSchema = z.object({
  messageId: z.string().min(1),
  status: messageStatusSchema,
  firstTextAt: z.string().nullable(),
});

const roundPausedSchema = z.object({
  roundId: z.string().min(1),
  messageId: z.string().min(1),
});

const roundSettledSchema = z.object({
  roundId: z.string().min(1),
  status: z.enum(['settled', 'halted']),
  chargedCount: z.number().int().nonnegative(),
  balanceFish: z.number().int().nullable(),
});

const errorSchema = z.object({
  code: z.string().min(1),
  message: z.string(),
});

export function parseStreamEvent(raw: RawSseEvent): StreamEvent | null {
  let payload: unknown;
  try {
    payload = JSON.parse(raw.data);
  } catch {
    throw new ConversationError('invalid-response', '事件流数据不是合法 JSON');
  }

  switch (raw.event) {
    case 'ack': {
      const parsed = ackSchema.safeParse(payload);
      if (!parsed.success) break;
      return { type: 'ack', ...parsed.data };
    }
    case 'seats': {
      const parsed = seatsSchema.safeParse(payload);
      if (!parsed.success) break;
      return { type: 'seats', seats: parsed.data.seats };
    }
    case 'seat_start': {
      const parsed = seatStartSchema.safeParse(payload);
      if (!parsed.success) break;
      return { type: 'seat_start', ...parsed.data };
    }
    case 'delta': {
      const parsed = deltaSchema.safeParse(payload);
      if (!parsed.success) break;
      return { type: 'delta', ...parsed.data };
    }
    case 'seat_done': {
      const parsed = seatDoneSchema.safeParse(payload);
      if (!parsed.success) break;
      return { type: 'seat_done', ...parsed.data };
    }
    case 'round_paused': {
      const parsed = roundPausedSchema.safeParse(payload);
      if (!parsed.success) break;
      return { type: 'round_paused', ...parsed.data };
    }
    case 'round_settled': {
      const parsed = roundSettledSchema.safeParse(payload);
      if (!parsed.success) break;
      return { type: 'round_settled', ...parsed.data };
    }
    case 'error': {
      const parsed = errorSchema.safeParse(payload);
      if (!parsed.success) break;
      return { type: 'error', ...parsed.data };
    }
    default:
      return null;
  }
  throw new ConversationError('invalid-response', `${raw.event} 事件不符合契约`);
}
