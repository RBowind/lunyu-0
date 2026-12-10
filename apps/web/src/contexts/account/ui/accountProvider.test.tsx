import { QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook } from '@testing-library/react';
import type { ReactNode } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { createQueryClient } from '../../../bootstrap/queryClient';
import { createStaticMePort } from '../../../test/mePort';
import { conversationQueryRootKey } from '../../conversation/app/conversation';
import type { GuestClaimPort, LoginPort } from '../app/me';
import { viewerQueryKey } from '../app/me';
import { AccountProvider, useClaimRetry, useSignIn } from './accountProvider';

type Harness = {
  readonly claims: string[];
  readonly invalidated: string[];
  readonly wrapper: ({ children }: { children: ReactNode }) => ReactNode;
};

function setup(options: {
  readonly signIn?: () => Promise<void>;
  readonly claim?: (guestId: string) => Promise<number>;
  readonly guestId?: () => string;
}): Harness {
  const claims: string[] = [];
  const login: LoginPort = { signIn: options.signIn ?? (() => Promise.resolve()) };
  const claim: GuestClaimPort = {
    claim(guestId: string) {
      claims.push(guestId);
      return options.claim?.(guestId) ?? Promise.resolve(0);
    },
  };
  const queryClient = createQueryClient();
  const invalidated: string[] = [];
  const spy = vi.spyOn(queryClient, 'invalidateQueries');
  spy.mockImplementation((filters) => {
    const key = filters?.queryKey;
    if (Array.isArray(key) && key.length > 0) invalidated.push(String(key[0]));
    return Promise.resolve();
  });

  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>
      <AccountProvider
        me={createStaticMePort()}
        login={login}
        claim={claim}
        guestId={options.guestId ?? (() => 'guest-before')}
      >
        {children}
      </AccountProvider>
    </QueryClientProvider>
  );
  return { claims, invalidated, wrapper };
}

function useSignInAndClaimRetry() {
  return { signIn: useSignIn(), claimRetry: useClaimRetry() };
}

async function signInThrough(harness: Harness): Promise<void> {
  const { result } = renderHook(() => useSignIn(), { wrapper: harness.wrapper });
  await act(async () => {
    await result.current();
  });
}

describe('useSignIn', () => {
  it('登录后带登录前的游客标识认领一次并刷新账户与会话查询', async () => {
    let currentGuest = 'guest-before';
    const harness = setup({
      guestId: () => currentGuest,
      signIn: () => {
        currentGuest = 'guest-after';
        return Promise.resolve();
      },
    });

    await signInThrough(harness);

    expect(harness.claims).toEqual(['guest-before']);
    expect(harness.invalidated).toContain(viewerQueryKey[0]);
    expect(harness.invalidated).toContain(conversationQueryRootKey[0]);
  });

  it('认领失败不阻塞登录，账户状态照样刷新', async () => {
    const harness = setup({ claim: () => Promise.reject(new Error('db down')) });

    await expect(signInThrough(harness)).resolves.toBeUndefined();
    expect(harness.claims).toHaveLength(1);
    expect(harness.invalidated).toContain(viewerQueryKey[0]);
  });
});

describe('认领失败', () => {
  it('认领失败不阻塞登录，但留下一次可重试的提示并写警告日志', async () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    const harness = setup({ claim: () => Promise.reject(new Error('db down')) });
    const { result } = renderHook(() => useSignInAndClaimRetry(), { wrapper: harness.wrapper });

    await act(async () => {
      await result.current.signIn();
    });

    expect(harness.claims).toEqual(['guest-before']);
    expect(harness.invalidated).toContain(viewerQueryKey[0]);
    expect(result.current.claimRetry).not.toBeNull();
    expect(warn).toHaveBeenCalled();
    warn.mockRestore();
  });

  it('重试认领成功后提示消失，只再认领一次', async () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    let attempts = 0;
    const harness = setup({
      claim: () => {
        attempts += 1;
        return attempts === 1 ? Promise.reject(new Error('db down')) : Promise.resolve(1);
      },
    });
    const { result } = renderHook(() => useSignInAndClaimRetry(), { wrapper: harness.wrapper });

    await act(async () => {
      await result.current.signIn();
    });
    expect(result.current.claimRetry).not.toBeNull();

    await act(async () => {
      await result.current.claimRetry?.retry();
    });

    expect(harness.claims).toEqual(['guest-before', 'guest-before']);
    expect(result.current.claimRetry).toBeNull();
    expect(harness.invalidated).toContain(conversationQueryRootKey[0]);
    warn.mockRestore();
  });

  it('点「不用了」收起提示，不再重试', async () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    const harness = setup({ claim: () => Promise.reject(new Error('db down')) });
    const { result } = renderHook(() => useSignInAndClaimRetry(), { wrapper: harness.wrapper });

    await act(async () => {
      await result.current.signIn();
    });
    act(() => {
      result.current.claimRetry?.dismiss();
    });

    expect(result.current.claimRetry).toBeNull();
    expect(harness.claims).toEqual(['guest-before']);
    warn.mockRestore();
  });
});
