import { QueryClientProvider } from '@tanstack/react-query';
import { render } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { createFixtureViewerReader } from '../contexts/account/adapters/fixture/viewer';
import type { Viewer } from '../contexts/account/domain/viewer';
import { BalanceProvider } from '../contexts/account/ui';
import type { TestDirectoryFixture } from '../contexts/catalog/adapters/fixture/sageDirectoryFixture';
import { createHttpSageDirectory } from '../contexts/catalog/adapters/http/sageDirectoryHttp';
import { SageDirectoryProvider } from '../contexts/catalog/ui/sageDirectoryProvider';
import { createHttpConversationPort } from '../contexts/conversation/adapters/http/conversationHttp';
import type { ConversationPort } from '../contexts/conversation/app/conversation';
import { ConversationProvider } from '../contexts/conversation/ui';
import { createQueryClient } from '../bootstrap/queryClient';
import { createHttpClient } from '../platform/http';
import { AppRoutes } from '../routes';

export type RenderAppOptions = {
  readonly initialEntries?: readonly string[];
  readonly conversationPort?: ConversationPort;
  readonly viewer?: Viewer;
  readonly directoryFixture?: TestDirectoryFixture;
};

function isEntries(value: readonly string[] | RenderAppOptions): value is readonly string[] {
  return Array.isArray(value);
}

export function renderApp(options?: RenderAppOptions): ReturnType<typeof render> & {
  queryClient: ReturnType<typeof createQueryClient>;
};
export function renderApp(
  initialEntries: readonly string[],
  options?: RenderAppOptions,
): ReturnType<typeof render> & { queryClient: ReturnType<typeof createQueryClient> };

export function renderApp(
  first: readonly string[] | RenderAppOptions = {},
  options: RenderAppOptions = {},
) {
  const settings = isEntries(first) ? options : first;
  const initialEntries = isEntries(first) ? first : (settings.initialEntries ?? ['/']);
  const { viewer, directoryFixture } = settings;
  const queryClient = createQueryClient();
  const directoryPort = createHttpSageDirectory(createHttpClient({ baseUrl: '' }));
  const conversationPort =
    settings.conversationPort ??
    createHttpConversationPort({
      baseUrl: '',
      accountRef: 'test-account',
    });

  const view = render(
    <QueryClientProvider client={queryClient}>
      <SageDirectoryProvider port={directoryPort} testFixture={directoryFixture}>
        <ConversationProvider port={conversationPort}>
          <BalanceProvider reader={createFixtureViewerReader(viewer)}>
            <MemoryRouter initialEntries={[...initialEntries]}>
              <AppRoutes />
            </MemoryRouter>
          </BalanceProvider>
        </ConversationProvider>
      </SageDirectoryProvider>
    </QueryClientProvider>,
  );

  return { ...view, queryClient };
}
