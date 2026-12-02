export type SageFixture = {
  readonly id: number;
  readonly name: string;
  readonly title: string;
  readonly lifeLabel: string;
  readonly portraitUrl: string;
  readonly welcome: string;
  readonly questions: readonly string[];
  readonly status: 'online' | 'offline';
};

export type SageDirectoryFixture = {
  readonly total: number;
  readonly sages: readonly SageFixture[];
};

export type ViewerFixture = {
  readonly authed: boolean;
  readonly balanceFish?: number;
  readonly guestRemaining?: number;
};

export type DirectoryFixture =
  | { readonly state: 'empty' }
  | { readonly state: 'pending' }
  | { readonly state: 'error'; readonly previous?: SageDirectoryFixture };

export type InjectedFixtures = {
  readonly viewer?: ViewerFixture;
  readonly directory?: DirectoryFixture;
};

const FIRST_TWELVE = [
  { id: 60, name: '悉达多-乔达摩', title: '觉者 · 思想家', lifeLabel: '前480 — 前400' },
  { id: 3, name: '孔子', title: '思想家 · 教育家', lifeLabel: '前551 — 前479' },
  { id: 1, name: '苏格拉底', title: '古希腊哲学家', lifeLabel: '前470 — 前399' },
  { id: 4, name: '老子', title: '道家始祖', lifeLabel: '前571 — 前471' },
  { id: 6, name: '庄子', title: '道家代表 · 逍遥', lifeLabel: '前369 — 前286' },
  { id: 15, name: '王阳明', title: '心学集大成者', lifeLabel: '1472 — 1529' },
  { id: 2, name: '亚里士多德', title: '古希腊哲学家', lifeLabel: '前384 — 前322' },
  { id: 5, name: '柏拉图', title: '理念论者', lifeLabel: '前427 — 前347' },
  { id: 55, name: '尼采', title: '19世纪德国哲学家', lifeLabel: '1844 — 1900' },
  { id: 39, name: '鲁迅', title: '中国现代文学奠基人', lifeLabel: '1881 — 1936' },
  { id: 44, name: '图灵', title: '计算机科学之父', lifeLabel: '1912 — 1954' },
  { id: 46, name: '巴菲特', title: '股神、价值投资集大成者', lifeLabel: '1930 — 在世' },
] as const;

export function createSageDirectory(total = 43): SageDirectoryFixture {
  const sages: SageFixture[] = Array.from({ length: total }, (_, index) => {
    const seed = FIRST_TWELVE[index];
    if (seed !== undefined) {
      return {
        ...seed,
        portraitUrl: `assets/portraits/sage-${String(seed.id)}.webp`,
        welcome: '你好。',
        questions: ['一', '二', '三'],
        status: 'online',
      };
    }
    const id = 100 + index;
    return {
      id,
      name: `智者${String(index + 1)}`,
      title: '思想家',
      lifeLabel: '1900 — 1980',
      portraitUrl: `assets/portraits/sage-${String(id)}.webp`,
      welcome: '你好。',
      questions: ['一', '二', '三'],
      status: 'online',
    };
  });
  return { total, sages };
}

export const QUOTA_VIEWER: ViewerFixture = { authed: true, balanceFish: 20 };
export const GUEST_VIEWER: ViewerFixture = { authed: false, guestRemaining: 3 };
