import { createContext, useContext, type ReactNode } from 'react';
import type { ViewerReader } from '../app/viewer';
import type { Viewer } from '../domain/viewer';

const ViewerContext = createContext<ViewerReader | null>(null);

// AppProviders 仍按 BalanceProvider 装配；议题 14 接入 GET /api/v1/me 后改名 ViewerProvider。
export function BalanceProvider({
  reader,
  children,
}: {
  reader: ViewerReader;
  children: ReactNode;
}) {
  return <ViewerContext.Provider value={reader}>{children}</ViewerContext.Provider>;
}

export function useViewer(): Viewer {
  const reader = useContext(ViewerContext);
  if (reader === null) throw new Error('useViewer 必须在 BalanceProvider 内使用');
  return reader.read();
}
