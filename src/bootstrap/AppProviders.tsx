import { QueryClientProvider, type QueryClient } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import type { LoginPort, MePort } from '../contexts/account/app/me';
import { AccountProvider } from '../contexts/account/ui';
import type { SageDirectoryPort } from '../contexts/catalog/app/directory';
import { SageDirectoryProvider } from '../contexts/catalog/ui/sageDirectoryProvider';
import type { ConversationPort } from '../contexts/conversation/app/conversation';
import { ConversationProvider } from '../contexts/conversation/ui';

export function AppProviders({
  queryClient,
  directoryPort,
  conversationPort,
  mePort,
  loginPort,
  children,
}: {
  queryClient: QueryClient;
  directoryPort: SageDirectoryPort;
  conversationPort: ConversationPort;
  mePort: MePort;
  loginPort: LoginPort;
  children: ReactNode;
}) {
  return (
    <QueryClientProvider client={queryClient}>
      <SageDirectoryProvider port={directoryPort}>
        <ConversationProvider port={conversationPort}>
          <AccountProvider me={mePort} login={loginPort}>
            {children}
          </AccountProvider>
        </ConversationProvider>
      </SageDirectoryProvider>
    </QueryClientProvider>
  );
}
