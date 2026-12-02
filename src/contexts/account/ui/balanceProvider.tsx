import { createContext, useContext, type ReactNode } from 'react';
import type { BalanceReader } from '../app/balance';
import type { Balance } from '../domain/balance';

const BalanceContext = createContext<BalanceReader | null>(null);

export function BalanceProvider({
  reader,
  children,
}: {
  reader: BalanceReader;
  children: ReactNode;
}) {
  return <BalanceContext.Provider value={reader}>{children}</BalanceContext.Provider>;
}

export function useBalance(): Balance {
  const reader = useContext(BalanceContext);
  if (reader === null) throw new Error('useBalance 必须在 BalanceProvider 内使用');
  return reader.read();
}
