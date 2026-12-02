import { useState } from 'react';
import { BrowserRouter } from 'react-router';
import { createFixtureBalanceReader } from '../contexts/account/adapters/fixture/balance';
import { createHttpSageDirectory } from '../contexts/catalog/adapters/http/sageDirectoryHttp';
import { createHttpConversationPort } from '../contexts/conversation/adapters/http/conversationHttp';
import { apiBaseUrl } from '../platform/config';
import { createHttpClient } from '../platform/http';
import { AppRoutes } from '../routes';
import { AppProviders } from './AppProviders';
import { createQueryClient } from './queryClient';

export function App() {
  const [queryClient] = useState(createQueryClient);
  const [directoryPort] = useState(() =>
    createHttpSageDirectory(createHttpClient({ baseUrl: apiBaseUrl })),
  );
  const [conversationPort] = useState(() => createHttpConversationPort({ baseUrl: apiBaseUrl }));
  const [balanceReader] = useState(createFixtureBalanceReader);

  return (
    <AppProviders
      queryClient={queryClient}
      directoryPort={directoryPort}
      conversationPort={conversationPort}
      balanceReader={balanceReader}
    >
      <BrowserRouter>
        <AppRoutes />
      </BrowserRouter>
    </AppProviders>
  );
}
