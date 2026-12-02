import { createContext, useContext, useState, type ReactNode } from 'react';
import type { SageDirectoryPort } from '../app/directory';
import type { SageDirectory } from '../domain/sage';
import {
  createFixtureSageDirectory,
  readTestDirectoryFixture,
  type TestDirectoryFixture,
} from '../adapters/fixture/sageDirectoryFixture';

export type SageDirectorySource = {
  readonly port: SageDirectoryPort;
  readonly initialDirectory: SageDirectory | undefined;
};

const SageDirectoryContext = createContext<SageDirectorySource | null>(null);

export function SageDirectoryProvider({
  port,
  testFixture,
  children,
}: {
  port: SageDirectoryPort;
  testFixture?: TestDirectoryFixture | undefined;
  children: ReactNode;
}) {
  const [fixture] = useState<TestDirectoryFixture | undefined>(
    () => testFixture ?? readTestDirectoryFixture(),
  );
  const [source] = useState<SageDirectorySource>(() => {
    if (fixture === undefined) return { port, initialDirectory: undefined };
    return {
      port: createFixtureSageDirectory(fixture),
      initialDirectory: fixture.state === 'error' ? fixture.previous : undefined,
    };
  });

  return <SageDirectoryContext.Provider value={source}>{children}</SageDirectoryContext.Provider>;
}

export function useSageDirectorySource(): SageDirectorySource {
  const source = useContext(SageDirectoryContext);
  if (source === null) throw new Error('useSageDirectory 必须在 SageDirectoryProvider 内使用');
  return source;
}
