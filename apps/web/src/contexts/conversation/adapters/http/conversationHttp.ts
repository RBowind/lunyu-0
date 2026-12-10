import { z } from 'zod';
import {
  ConversationError,
  type ContinueRoundArguments,
  type ConversationPort,
  type MessagePageQuery,
  type StartRoundArguments,
} from '../../app/conversation';
import {
  messageStatuses,
  type ConversationSummary,
  type Message,
  type MessagePage,
} from '../../domain/message';
import type { StreamEvent } from '../../domain/streamEvent';
import type { Credentials } from '../../../account/app/session';
import { parseSseStream } from './sse';
import { parseStreamEvent } from './streamProtocol';

const conversationSchema = z.object({
  conversationId: z.string().min(1),
  kind: z.enum(['single', 'group']),
  seats: z.array(z.number().int().positive()).nullable(),
  created: z.boolean(),
});

const messageSchema = z.object({
  id: z.string().min(1),
  seq: z.number().int().nonnegative(),
  role: z.enum(['user', 'sage']),
  sageId: z.number().int().positive().nullable(),
  content: z.string(),
  status: z.enum(messageStatuses),
});

const messagePageSchema = z.object({
  items: z.array(messageSchema),
  nextBefore: z.number().int().positive().nullable(),
  hasMore: z.boolean(),
});

const errorSchema = z.object({ code: z.string() });

export type HttpConversationOptions = {
  readonly baseUrl: string;
  // 运行时按当前凭证取头：登录前带游客标识，登录后带账号标识。
  readonly credentials?: () => Credentials;
  readonly accountRef?: string;
  readonly guestId?: string;
  readonly mode?: 'account' | 'guest';
  readonly fetchImpl?: typeof fetch;
};

async function readErrorCode(response: Response): Promise<string | null> {
  try {
    const parsed = errorSchema.safeParse(await response.json());
    return parsed.success ? parsed.data.code : null;
  } catch {
    return null;
  }
}

function mapHttpError(status: number, code: string | null): ConversationError {
  if (status === 401) return new ConversationError('unauthenticated', '需要凭证才能进入对话');
  // 第 4 次游客开轮返回 429；403 留给尚未升级的服务端。
  if ((status === 403 || status === 429) && code === 'GUEST_EXHAUSTED') {
    return new ConversationError('guest-exhausted', '免费体验用完了');
  }
  if (status === 404 && code === 'SAGE_OFFLINE') {
    return new ConversationError('sage-offline', '这位智者暂时不在');
  }
  if (status === 404 && code === 'MESSAGE_NOT_FOUND') {
    return new ConversationError('message-not-found', '这条应答不属于本轮');
  }
  if (status === 404) return new ConversationError('not-found', '会话不存在');
  if (status === 409 && code === 'QUOTA_INSUFFICIENT') {
    return new ConversationError('quota-insufficient', '鱼元余额不足');
  }
  if (status === 409 && code === 'ROUND_NOT_PAUSED') {
    return new ConversationError('round-not-paused', '这一轮不在暂停状态');
  }
  if (status === 422 && code === 'MATCH_EMPTY') {
    return new ConversationError('match-empty', '这一批没有可论见的智者');
  }
  if (status === 409) return new ConversationError('round-in-progress', '这一轮还在生成');
  if (status === 400) return new ConversationError('invalid-input', '请求不符合契约');
  return new ConversationError('unavailable', `会话接口返回 ${String(status)}`);
}

function mapMessage(dto: MessagePage['items'][number]): Message {
  return {
    id: dto.id,
    seq: dto.seq,
    role: dto.role,
    sageId: dto.sageId,
    content: dto.content,
    status: dto.status,
  };
}

export function createHttpConversationPort(options: HttpConversationOptions): ConversationPort {
  const doFetch = options.fetchImpl ?? globalThis.fetch;
  const baseUrl = options.baseUrl;

  const baseHeaders = (): Record<string, string> => {
    const headers: Record<string, string> = { Accept: 'application/json' };
    if (options.accountRef !== undefined) {
      headers.Authorization = `Bearer dev:${options.accountRef}`;
      return headers;
    }
    const credentials = options.credentials?.();
    if (credentials?.kind === 'account') {
      headers.Authorization = `Bearer dev:${credentials.accountRef}`;
    } else if (credentials?.kind === 'guest') {
      headers['X-Guest-Id'] = credentials.guestId;
    }
    return headers;
  };

  async function parseJson<T>(response: Response, schema: z.ZodType<T>, label: string): Promise<T> {
    if (!response.ok) {
      throw mapHttpError(response.status, await readErrorCode(response));
    }
    let payload: unknown;
    try {
      payload = await response.json();
    } catch {
      throw new ConversationError('invalid-response', `${label}响应不是合法 JSON`);
    }
    const parsed = schema.safeParse(payload);
    if (!parsed.success) {
      throw new ConversationError('invalid-response', `${label}响应不符合契约`);
    }
    return parsed.data;
  }

  async function* readEvents(response: Response): AsyncIterable<StreamEvent> {
    if (response.body === null) {
      throw new ConversationError('invalid-response', '事件流没有正文');
    }
    for await (const raw of parseSseStream(response.body)) {
      const event = parseStreamEvent(raw);
      if (event !== null) yield event;
    }
  }

  return {
    async openSingle(sageId: number, signal: AbortSignal): Promise<ConversationSummary> {
      const response = await doFetch(`${baseUrl}/api/v1/conversations`, {
        method: 'POST',
        signal,
        headers: { ...baseHeaders(), 'Content-Type': 'application/json' },
        body: JSON.stringify({ kind: 'single', sageId }),
      });
      return parseJson(response, conversationSchema, '建会话');
    },

    async openGroup(signal: AbortSignal): Promise<ConversationSummary> {
      const response = await doFetch(`${baseUrl}/api/v1/conversations`, {
        method: 'POST',
        signal,
        headers: { ...baseHeaders(), 'Content-Type': 'application/json' },
        body: JSON.stringify({ kind: 'group' }),
      });
      return parseJson(response, conversationSchema, '开圆桌');
    },

    async listMessages(
      conversationId: string,
      signal: AbortSignal,
      query: MessagePageQuery = {},
    ): Promise<MessagePage> {
      const parameters = new URLSearchParams();
      if (query.before !== undefined) parameters.set('before', String(query.before));
      if (query.limit !== undefined) parameters.set('limit', String(query.limit));
      const suffix = parameters.size === 0 ? '' : `?${parameters.toString()}`;
      const response = await doFetch(
        `${baseUrl}/api/v1/conversations/${encodeURIComponent(conversationId)}/messages${suffix}`,
        { signal, headers: baseHeaders() },
      );
      const page = await parseJson(response, messagePageSchema, '历史分页');
      return { ...page, items: page.items.map(mapMessage) };
    },

    async *startRound(arguments_: StartRoundArguments): AsyncIterable<StreamEvent> {
      const response = await doFetch(
        `${baseUrl}/api/v1/conversations/${encodeURIComponent(arguments_.conversationId)}/rounds`,
        {
          method: 'POST',
          signal: arguments_.signal,
          headers: { ...baseHeaders(), 'Content-Type': 'application/json' },
          body: JSON.stringify({
            requestId: arguments_.requestId,
            input: arguments_.input,
            trigger: arguments_.trigger ?? 'question',
            ...(arguments_.mentionSageId === undefined
              ? {}
              : { mentionSageId: arguments_.mentionSageId }),
          }),
        },
      );
      if (!response.ok) {
        throw mapHttpError(response.status, await readErrorCode(response));
      }
      yield* readEvents(response);
    },

    async *continueRound(arguments_: ContinueRoundArguments): AsyncIterable<StreamEvent> {
      const body: Record<string, unknown> = { action: arguments_.action };
      if (arguments_.messageId !== undefined) body.messageId = arguments_.messageId;
      const response = await doFetch(
        `${baseUrl}/api/v1/rounds/${encodeURIComponent(arguments_.roundId)}/continue`,
        {
          method: 'POST',
          signal: arguments_.signal,
          headers: { ...baseHeaders(), 'Content-Type': 'application/json' },
          body: JSON.stringify(body),
        },
      );
      if (!response.ok) {
        throw mapHttpError(response.status, await readErrorCode(response));
      }
      yield* readEvents(response);
    },
  };
}
