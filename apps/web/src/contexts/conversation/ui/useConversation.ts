import { useCallback } from 'react';
import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  conversationQueryKey,
  loadConversation,
  loadMessages,
  messagesPageSize,
  messagesQueryKey,
} from '../app/conversation';
import { useConversationPort } from './conversationProvider';

export function useOpenConversation(sageId: number, enabled: boolean) {
  const port = useConversationPort();
  return useQuery({
    queryKey: conversationQueryKey(sageId),
    queryFn: ({ signal }) => loadConversation(port, sageId, signal),
    enabled,
    retry: false,
  });
}

// 最近一页随时可能因为新一轮而变长，场景里又允许向上翻页，所以用无限查询按序号向前取。
export function useConversationMessages(conversationId: string | undefined) {
  const port = useConversationPort();
  const queryClient = useQueryClient();
  const queryKey = messagesQueryKey(conversationId ?? 'none');
  const query = useInfiniteQuery({
    queryKey,
    queryFn: ({ pageParam, signal }) =>
      loadMessages(port, conversationId ?? '', signal, {
        ...(pageParam === undefined ? {} : { before: pageParam }),
        limit: messagesPageSize,
      }),
    initialPageParam: undefined as number | undefined,
    getNextPageParam: (lastPage) =>
      lastPage.hasMore && lastPage.nextBefore !== null ? lastPage.nextBefore : undefined,
    enabled: conversationId !== undefined,
    retry: false,
  });

  // 只重取最近一页并收起已翻到的旧页：新一轮会让旧页的游标错位，收起后从最近一页重新往前翻不会漏。
  const refreshLatest = useCallback(async () => {
    if (conversationId === undefined) return;
    try {
      const latest = await loadMessages(
        port,
        conversationId,
        new AbortController().signal,
        { limit: messagesPageSize },
      );
      queryClient.setQueryData(queryKey, { pages: [latest], pageParams: [undefined] });
    } catch {
      // 正文已经落在页面上，取不到最新一页时保留现有历史，不打断对话。
    }
  }, [conversationId, port, queryClient, queryKey]);

  return { ...query, refreshLatest };
}
