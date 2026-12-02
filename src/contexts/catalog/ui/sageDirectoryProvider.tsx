import { createContext, useContext, type ReactNode } from 'react';
import type { SageDirectoryPort } from '../app/directory';

const SageDirectoryContext = createContext<SageDirectoryPort | null>(null);

export function SageDirectoryProvider({
  port,
  children,
}: {
  port: SageDirectoryPort;
  children: ReactNode;
}) {
  return <SageDirectoryContext.Provider value={port}>{children}</SageDirectoryContext.Provider>;
}

export function useSageDirectoryPort(): SageDirectoryPort {
  const port = useContext(SageDirectoryContext);
  if (port === null) throw new Error('useSageDirectory 必须在 SageDirectoryProvider 内使用');
  return port;
}
