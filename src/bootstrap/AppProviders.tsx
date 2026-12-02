import { QueryClientProvider, type QueryClient } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import type { BalanceReader } from '../contexts/account/app/balance';
import { BalanceProvider } from '../contexts/account/ui';
import type { SageDirectoryPort } from '../contexts/catalog/app/directory';
import { SageDirectoryProvider } from '../contexts/catalog/ui/sageDirectoryProvider';
import type { ConversationPort } from '../contexts/conversation/app/conversation';
import { ConversationProvider } from '../contexts/conversation/ui';

export function AppProviders({
  queryClient,
  directoryPort,
  conversationPort,
  balanceReader,
  children,
}: {
  queryClient: QueryClient;
  directoryPort: SageDirectoryPort;
  conversationPort: ConversationPort;
  balanceReader: BalanceReader;
  children: ReactNode;
}) {
  return (
    <QueryClientProvider client={queryClient}>
      <SageDirectoryProvider port={directoryPort}>
        <ConversationProvider port={conversationPort}>
          <BalanceProvider reader={balanceReader}>{children}</BalanceProvider>
        </ConversationProvider>
      </SageDirectoryProvider>
    </QueryClientProvider>
  );
}
