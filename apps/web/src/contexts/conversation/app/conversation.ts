import type { ConversationSummary, Message, MessagePage } from '../domain/message';
import type { StreamEvent } from '../domain/streamEvent';

export const conversationQueryRootKey = ['conversation'] as const;

export const conversationQueryKey = (sageId: number) => ['conversation', 'single', sageId] as const;

export const messagesQueryKey = (conversationId: string) =>
  ['conversation', conversationId, 'messages'] as const;

export const messagesPageSize = 30;

export type MessagePageQuery = {
  readonly before?: number;
  readonly limit?: number;
};

// 一轮的由来：提问开新桌；追问沿用当轮阵容让全部座位再答；点名只让被点者答一条。
export type RoundTrigger = 'question' | 'followup' | 'mention';

export type StartRoundArguments = {
  readonly conversationId: string;
  readonly requestId: string;
  readonly input: string;
  readonly trigger?: RoundTrigger;
  readonly mentionSageId?: number;
  readonly signal: AbortSignal;
};

export type ContinueAction = 'retry' | 'next';

export type ContinueRoundArguments = {
  readonly roundId: string;
  readonly action: ContinueAction;
  readonly messageId?: string;
  readonly signal: AbortSignal;
};

export type ConversationPort = {
  openSingle(sageId: number, signal: AbortSignal): Promise<ConversationSummary>;
  openGroup(signal: AbortSignal): Promise<ConversationSummary>;
  listMessages(
    conversationId: string,
    signal: AbortSignal,
    query?: MessagePageQuery,
  ): Promise<MessagePage>;
  startRound(arguments_: StartRoundArguments): AsyncIterable<StreamEvent>;
  continueRound(arguments_: ContinueRoundArguments): AsyncIterable<StreamEvent>;
};

export type ConversationErrorCode =
  | 'sage-offline'
  | 'not-found'
  | 'round-in-progress'
  | 'match-empty'
  | 'round-not-paused'
  | 'message-not-found'
  | 'invalid-input'
  | 'unauthenticated'
  | 'guest-exhausted'
  | 'quota-insufficient'
  | 'unavailable'
  | 'invalid-response'
  | 'aborted';

export class ConversationError extends Error {
  readonly code: ConversationErrorCode;
  readonly retryable: boolean;

  constructor(code: ConversationErrorCode, message: string) {
    super(message);
    this.name = 'ConversationError';
    this.code = code;
    this.retryable =
      code === 'unavailable' || code === 'round-in-progress' || code === 'invalid-response';
  }
}

export function isAbortError(error: unknown): boolean {
  return (
    (error instanceof DOMException && error.name === 'AbortError') ||
    (error instanceof Error && error.name === 'AbortError')
  );
}

export async function loadConversation(
  port: ConversationPort,
  sageId: number,
  signal: AbortSignal,
): Promise<ConversationSummary> {
  return port.openSingle(sageId, signal);
}

export async function loadMessages(
  port: ConversationPort,
  conversationId: string,
  signal: AbortSignal,
  query: MessagePageQuery = {},
): Promise<MessagePage> {
  const page = await port.listMessages(conversationId, signal, query);
  const sorted = [...page.items].sort((left, right) => left.seq - right.seq);
  return { ...page, items: sorted };
}

export function mergeMessagePages(pages: readonly MessagePage[]): readonly Message[] {
  const byID = new Map<string, Message>();
  for (const page of pages) {
    for (const item of page.items) {
      byID.set(item.id, item);
    }
  }
  return [...byID.values()].sort((left, right) => left.seq - right.seq);
}
