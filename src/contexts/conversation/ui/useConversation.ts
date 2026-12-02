import { useQuery } from '@tanstack/react-query';
import {
  conversationQueryKey,
  loadConversation,
  loadMessages,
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

export function useConversationMessages(conversationId: string | undefined) {
  const port = useConversationPort();
  return useQuery({
    queryKey: messagesQueryKey(conversationId ?? 'none'),
    queryFn: ({ signal }) => loadMessages(port, conversationId ?? '', signal),
    enabled: conversationId !== undefined,
    retry: false,
  });
}
