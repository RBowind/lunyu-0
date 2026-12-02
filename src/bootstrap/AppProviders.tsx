import { QueryClientProvider, type QueryClient } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import type { BalanceReader } from '../contexts/account/app/balance';
import { BalanceProvider } from '../contexts/account/ui';
import type { SageDirectoryPort } from '../contexts/catalog/app/directory';
import { SageDirectoryProvider } from '../contexts/catalog/ui/sageDirectoryProvider';

export function AppProviders({
  queryClient,
  directoryPort,
  balanceReader,
  children,
}: {
  queryClient: QueryClient;
  directoryPort: SageDirectoryPort;
  balanceReader: BalanceReader;
  children: ReactNode;
}) {
  return (
    <QueryClientProvider client={queryClient}>
      <SageDirectoryProvider port={directoryPort}>
        <BalanceProvider reader={balanceReader}>{children}</BalanceProvider>
      </SageDirectoryProvider>
    </QueryClientProvider>
  );
}
