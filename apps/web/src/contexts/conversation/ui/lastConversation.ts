// 首页错误态要能回到上次的会话：进入聊天页时记下会话，首页只读这一条记录。
export type LastConversation =
  | { readonly kind: 'single'; readonly conversationId: string; readonly sageId: number }
  | { readonly kind: 'group'; readonly conversationId: string };

const STORAGE_KEY = 'lunyu.lastConversation';

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function isLastConversation(value: unknown): value is LastConversation {
  if (!isRecord(value)) return false;
  if (typeof value.conversationId !== 'string' || value.conversationId === '') return false;
  if (value.kind === 'group') return true;
  return (
    value.kind === 'single' &&
    typeof value.sageId === 'number' &&
    Number.isInteger(value.sageId) &&
    value.sageId > 0
  );
}

export function rememberConversation(entry: LastConversation): void {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(entry));
  } catch {
    // 隐私模式或存储已满时写不进：首页不显示这个出口，不影响对话本身。
  }
}

export function readLastConversation(): LastConversation | null {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (raw === null) return null;
    const parsed: unknown = JSON.parse(raw);
    return isLastConversation(parsed) ? parsed : null;
  } catch {
    return null;
  }
}

export function lastConversationPath(entry: LastConversation): string {
  return entry.kind === 'single'
    ? `/sages/${String(entry.sageId)}`
    : `/group/${encodeURIComponent(entry.conversationId)}`;
}
