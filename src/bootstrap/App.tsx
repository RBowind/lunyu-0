import { useState } from 'react';
import { BrowserRouter } from 'react-router';
import { createDevLoginPort } from '../contexts/account/adapters/dev/login';
import { createHttpMePort } from '../contexts/account/adapters/http/me';
import { createBrowserSessionStore } from '../contexts/account/adapters/http/session';
import { createHttpSageDirectory } from '../contexts/catalog/adapters/http/sageDirectoryHttp';
import { createHttpConversationPort } from '../contexts/conversation/adapters/http/conversationHttp';
import { apiBaseUrl } from '../platform/config';
import { createHttpClient } from '../platform/http';
import { AppRoutes } from '../routes';
import { AppProviders } from './AppProviders';
import { createQueryClient } from './queryClient';

export function App() {
  const [queryClient] = useState(createQueryClient);
  const [session] = useState(createBrowserSessionStore);
  const [directoryPort] = useState(() =>
    createHttpSageDirectory(createHttpClient({ baseUrl: apiBaseUrl })),
  );
  const [conversationPort] = useState(() =>
    createHttpConversationPort({ baseUrl: apiBaseUrl, credentials: () => session.read() }),
  );
  const [mePort] = useState(() =>
    createHttpMePort({ baseUrl: apiBaseUrl, credentials: () => session.read() }),
  );
  const [loginPort] = useState(() => createDevLoginPort(session));

  return (
    <AppProviders
      queryClient={queryClient}
      directoryPort={directoryPort}
      conversationPort={conversationPort}
      mePort={mePort}
      loginPort={loginPort}
    >
      <BrowserRouter>
        <AppRoutes />
      </BrowserRouter>
    </AppProviders>
  );
}
