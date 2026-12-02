import { useQuery, useQueryClient } from '@tanstack/react-query';
import { createContext, useCallback, useContext, type ReactNode } from 'react';
import { conversationQueryRootKey } from '../../conversation/app/conversation';
import {
  viewerQueryKey,
  type GuestClaimPort,
  type LoginPort,
  type MePort,
  type ProfileInput,
} from '../app/me';
import type { Viewer } from '../domain/viewer';

type AccountServices = {
  readonly me: MePort;
  readonly login: LoginPort;
  readonly claim: GuestClaimPort;
  readonly guestId: () => string;
};

const AccountContext = createContext<AccountServices | null>(null);

export function AccountProvider({
  me,
  login,
  claim,
  guestId,
  children,
}: {
  me: MePort;
  login: LoginPort;
  claim: GuestClaimPort;
  guestId: () => string;
  children: ReactNode;
}) {
  return (
    <AccountContext.Provider value={{ me, login, claim, guestId }}>
      {children}
    </AccountContext.Provider>
  );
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

// 轮末只刷一次余额：按条计费的扣减在轮结束时一次性反映到界面。
export function useRefreshViewer(): () => Promise<void> {
  const queryClient = useQueryClient();
  return useCallback(async () => {
    await queryClient.invalidateQueries({ queryKey: viewerQueryKey });
  }, [queryClient]);
}

// 登录后先认领登录前游客标识名下的会话，再刷新账户与会话查询。
export function useSignIn(): () => Promise<void> {
  const { login, claim, guestId } = useServices();
  const queryClient = useQueryClient();
  return async () => {
    // 在写账号标识之前取游客标识，登录后存储里的游客标识可能已经被覆盖。
    const guestIdBeforeSignIn = guestId();
    await login.signIn();
    await queryClient.invalidateQueries({ queryKey: viewerQueryKey });

    try {
      await claim.claim(guestIdBeforeSignIn, new AbortController().signal);
    } catch {
      // 认领失败不影响登录：游客会话留在游客名下，账号照常进入。
    }
    await queryClient.invalidateQueries({ queryKey: conversationQueryRootKey });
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
