import { QueryClientProvider, type QueryClient } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import type { GuestClaimPort, LoginPort, MePort } from '../contexts/account/app/me';
import { AccountProvider } from '../contexts/account/ui';
import type { SageDirectoryPort } from '../contexts/catalog/app/directory';
import { SageDirectoryProvider } from '../contexts/catalog/ui/sageDirectoryProvider';
import type { ConversationPort } from '../contexts/conversation/app/conversation';
import { ConversationProvider } from '../contexts/conversation/ui';
import type { TopUpPort } from '../contexts/wallet/app/topup';
import { WalletProvider } from '../contexts/wallet/ui';

export function AppProviders({
  queryClient,
  directoryPort,
  conversationPort,
  mePort,
  loginPort,
  claimPort,
  guestId,
  topUpPort,
  children,
}: {
  queryClient: QueryClient;
  directoryPort: SageDirectoryPort;
  conversationPort: ConversationPort;
  mePort: MePort;
  loginPort: LoginPort;
  claimPort: GuestClaimPort;
  guestId: () => string;
  topUpPort: TopUpPort;
  children: ReactNode;
}) {
  return (
    <QueryClientProvider client={queryClient}>
      <SageDirectoryProvider port={directoryPort}>
        <ConversationProvider port={conversationPort}>
          <WalletProvider port={topUpPort}>
            <AccountProvider me={mePort} login={loginPort} claim={claimPort} guestId={guestId}>
              {children}
            </AccountProvider>
          </WalletProvider>
        </ConversationProvider>
      </SageDirectoryProvider>
    </QueryClientProvider>
  );
}
