import type { MePort, ProfileInput } from '../contexts/account/app/me';
import type { Viewer } from '../contexts/account/domain/viewer';

export const DEFAULT_VIEWER: Viewer = {
  authed: true,
  balanceFish: 10_000,
  guestRemaining: null,
  profileCompleted: true,
};

export type TestMePort = MePort & {
  readonly savedProfiles: ProfileInput[];
  setViewer(viewer: Viewer): void;
};

// 单元测试用的静态账户端口：读当前值，写资料后把资料标成已完成。
export function createStaticMePort(initial: Viewer = DEFAULT_VIEWER): TestMePort {
  let current = initial;
  const savedProfiles: ProfileInput[] = [];

  return {
    savedProfiles,
    setViewer(viewer: Viewer): void {
      current = viewer;
    },
    read(): Promise<Viewer> {
      return Promise.resolve(current);
    },
    saveProfile(input: ProfileInput): Promise<void> {
      savedProfiles.push(input);
      if (current.authed) {
        current = { ...current, profileCompleted: true };
      }
      return Promise.resolve();
    },
  };
}

// 读取一直挂着，用来验证「未取到时余额位显示—」。
export function createPendingMePort(): MePort {
  return {
    read(): Promise<Viewer> {
      return new Promise<Viewer>(() => {});
    },
    saveProfile(): Promise<void> {
      return Promise.reject(new Error('资料还没到就提交'));
    },
  };
}
