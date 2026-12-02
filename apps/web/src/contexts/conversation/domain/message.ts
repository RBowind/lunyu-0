export const messageStatuses = ['thinking', 'speaking', 'done', 'cut'] as const;

export type MessageStatus = (typeof messageStatuses)[number];

export type MessageRole = 'user' | 'sage';

export type Message = {
  readonly id: string;
  readonly seq: number;
  readonly role: MessageRole;
  readonly sageId: number | null;
  readonly content: string;
  readonly status: MessageStatus;
};

export type MessagePage = {
  readonly items: readonly Message[];
  readonly nextBefore: number | null;
  readonly hasMore: boolean;
};

export type ConversationSummary = {
  readonly conversationId: string;
  readonly kind: 'single' | 'group';
  readonly seats: readonly number[] | null;
  readonly created: boolean;
};
