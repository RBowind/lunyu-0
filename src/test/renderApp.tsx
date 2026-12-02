import { QueryClientProvider } from '@tanstack/react-query';
import { render } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { createFixtureBalanceReader } from '../contexts/account/adapters/fixture/balance';
import { BalanceProvider } from '../contexts/account/ui';
import { createHttpSageDirectory } from '../contexts/catalog/adapters/http/sageDirectoryHttp';
import { SageDirectoryProvider } from '../contexts/catalog/ui/sageDirectoryProvider';
import { createHttpConversationPort } from '../contexts/conversation/adapters/http/conversationHttp';
import type { ConversationPort } from '../contexts/conversation/app/conversation';
import { ConversationProvider } from '../contexts/conversation/ui';
import { createQueryClient } from '../bootstrap/queryClient';
import { createHttpClient } from '../platform/http';
import { AppRoutes } from '../routes';

export type RenderAppOptions = {
  readonly conversationPort?: ConversationPort;
};

export function renderApp(
  initialEntries: readonly string[] = ['/'],
  options: RenderAppOptions = {},
) {
  const queryClient = createQueryClient();
  const directoryPort = createHttpSageDirectory(createHttpClient({ baseUrl: '' }));
  const conversationPort =
    options.conversationPort ??
    createHttpConversationPort({
      baseUrl: '',
      accountRef: 'test-account',
    });

  const view = render(
    <QueryClientProvider client={queryClient}>
      <SageDirectoryProvider port={directoryPort}>
        <ConversationProvider port={conversationPort}>
          <BalanceProvider reader={createFixtureBalanceReader()}>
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
