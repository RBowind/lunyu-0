import { QueryClientProvider } from '@tanstack/react-query';
import { render } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { createFixtureViewerReader } from '../contexts/account/adapters/fixture/viewer';
import type { Viewer } from '../contexts/account/domain/viewer';
import { BalanceProvider } from '../contexts/account/ui';
import type { TestDirectoryFixture } from '../contexts/catalog/adapters/fixture/sageDirectoryFixture';
import { createHttpSageDirectory } from '../contexts/catalog/adapters/http/sageDirectoryHttp';
import { SageDirectoryProvider } from '../contexts/catalog/ui/sageDirectoryProvider';
import { createQueryClient } from '../bootstrap/queryClient';
import { createHttpClient } from '../platform/http';
import { AppRoutes } from '../routes';

export type RenderAppOptions = {
  readonly initialEntries?: readonly string[];
  readonly viewer?: Viewer;
  readonly directoryFixture?: TestDirectoryFixture;
};

export function renderApp(options: RenderAppOptions = {}) {
  const { initialEntries = ['/'], viewer, directoryFixture } = options;
  const queryClient = createQueryClient();
  const directoryPort = createHttpSageDirectory(createHttpClient({ baseUrl: '' }));

  const view = render(
    <QueryClientProvider client={queryClient}>
      <SageDirectoryProvider port={directoryPort} testFixture={directoryFixture}>
        <BalanceProvider reader={createFixtureViewerReader(viewer)}>
          <MemoryRouter initialEntries={[...initialEntries]}>
            <AppRoutes />
          </MemoryRouter>
        </BalanceProvider>
      </SageDirectoryProvider>
    </QueryClientProvider>,
  );

  return { ...view, queryClient };
}
