import { useQueryClient } from '@tanstack/react-query';
import { createContext, useCallback, useContext, type ReactNode } from 'react';
import { viewerQueryKey } from '../../account/app/me';
import type { TopUpPort, TopUpResult } from '../app/topup';

const WalletContext = createContext<TopUpPort | null>(null);

export function WalletProvider({
  port,
  children,
}: {
  port: TopUpPort;
  children: ReactNode;
}) {
  return <WalletContext.Provider value={port}>{children}</WalletContext.Provider>;
}

// 兑换成功后作废账户查询，余额在抽屉与首页同时刷新。
export function useRedeemCode(): (code: string) => Promise<TopUpResult> {
  const port = useContext(WalletContext);
  if (port === null) throw new Error('补额必须在 WalletProvider 内使用');
  const queryClient = useQueryClient();
  return useCallback(
    async (code: string) => {
      const result = await port.redeem(code, new AbortController().signal);
      await queryClient.invalidateQueries({ queryKey: viewerQueryKey });
      return result;
    },
    [port, queryClient],
  );
}
