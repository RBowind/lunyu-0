import { createContext, useContext, type ReactNode } from 'react';
import type { ConversationPort } from '../app/conversation';

const ConversationContext = createContext<ConversationPort | null>(null);

export function ConversationProvider({
  port,
  children,
}: {
  port: ConversationPort;
  children: ReactNode;
}) {
  return <ConversationContext.Provider value={port}>{children}</ConversationContext.Provider>;
}

export function useConversationPort(): ConversationPort {
  const port = useContext(ConversationContext);
  if (port === null) throw new Error('会话组件必须在 ConversationProvider 内使用');
  return port;
}
