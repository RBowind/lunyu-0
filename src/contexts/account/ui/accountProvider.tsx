import { useQuery, useQueryClient } from '@tanstack/react-query';
import { createContext, useContext, type ReactNode } from 'react';
import { viewerQueryKey, type LoginPort, type MePort, type ProfileInput } from '../app/me';
import type { Viewer } from '../domain/viewer';

type AccountServices = { readonly me: MePort; readonly login: LoginPort };

const AccountContext = createContext<AccountServices | null>(null);

export function AccountProvider({
  me,
  login,
  children,
}: {
  me: MePort;
  login: LoginPort;
  children: ReactNode;
}) {
  return <AccountContext.Provider value={{ me, login }}>{children}</AccountContext.Provider>;
}

function useServices(): AccountServices {
  const services = useContext(AccountContext);
  if (services === null) throw new Error('账户状态必须在 AccountProvider 内使用');
  return services;
}

// 取不到时返回 null，页面据此显示「—」且不先当游客。
export function useViewer(): Viewer | null {
  const { me } = useServices();
  const query = useQuery({
    queryKey: viewerQueryKey,
    queryFn: ({ signal }) => me.read(signal),
    retry: false,
  });
  return query.data ?? null;
}

export function useSignIn(): () => Promise<void> {
  const { login } = useServices();
  const queryClient = useQueryClient();
  return async () => {
    await login.signIn();
    await queryClient.invalidateQueries({ queryKey: viewerQueryKey });
  };
}

export function useSaveProfile(): (input: ProfileInput) => Promise<void> {
  const { me } = useServices();
  const queryClient = useQueryClient();
  return async (input) => {
    await me.saveProfile(input, new AbortController().signal);
    await queryClient.invalidateQueries({ queryKey: viewerQueryKey });
  };
}
