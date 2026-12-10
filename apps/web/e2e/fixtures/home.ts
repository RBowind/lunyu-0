export type SageFixture = {
  readonly id: number;
  readonly name: string;
  readonly title: string;
  readonly lifeLabel: string;
  readonly portraitUrl: string;
  readonly welcome: string;
  readonly questions: readonly string[];
  readonly status: 'online' | 'offline';
  readonly seaGroup: string;
  readonly characterType: 'human' | 'original';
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

type SageSeed = readonly [
  id: number,
  name: string,
  title: string,
  lifeLabel: string,
  seaGroup: string,
  characterType: 'human' | 'original',
  portraitFile: string,
];

const SAGE_SEEDS: readonly SageSeed[] = [
  [4, '老子', '道家创始人', '前571 — 前471', 'human_sages', 'human', 'sage-4.webp'],
  [3, '孔子', '儒家创始人', '前551 — 前479', 'human_sages', 'human', 'sage-3.webp'],
  [60, '悉达多-乔达摩', '佛教创始人', '前480 — 前400', 'human_sages', 'human', 'sage-60.webp'],
  [1, '苏格拉底', '西方哲学奠基者', '前470 — 前399', 'human_sages', 'human', 'sage-1.webp'],
  [5, '柏拉图', '系统哲学构建者', '前427 — 前347', 'human_sages', 'human', 'sage-5.webp'],
  [2, '亚里士多德', '科学方法领导者', '前384 — 前322', 'human_sages', 'human', 'sage-2.webp'],
  [41, '渊玄', '问渊的守望者', '1889 — 1951', 'origin', 'original', 'sage-41.webp'],
  [55, '无相', '空明遗脉的行愿者', '1844 — 1900', 'origin', 'original', 'sage-55.webp'],
  [25, '问潮', '诘问潮庭的破题者', '1724 — 1804', 'origin', 'original', 'sage-25.webp'],
  [15, '知微', '微澜的辨伪者', '1472 — 1529', 'origin', 'original', 'sage-15.webp'],
  [6, '守衡', '衡律初潮的校准者', '前369 — 前286', 'origin', 'original', 'sage-6.webp'],
  [13, '逆鳞', '逆潮旧训的重审者', '前545 — 前470', 'origin', 'original', 'sage-13.webp'],
  [56, '金策', '珊港复兴的开埠者', '1949 — 在世', 'creation', 'original', 'sage-56.webp'],
  [50, '伏利', '泡沫退潮的守险者', '1932 — 2022', 'creation', 'original', 'sage-50.webp'],
  [47, '开鳍', '飞流新航的开拓者', '1930 — 在世', 'creation', 'original', 'sage-47.webp'],
  [46, '度支', '粮潮账册的纠偏者', '1930 — 在世', 'creation', 'original', 'sage-46.webp'],
  [23, '戟海', '争航锋线的止戈者', '1924 — 2023', 'creation', 'original', 'sage-23.webp'],
  [42, '统筹', '议庭协作的织序者', '1894 — 1976', 'creation', 'original', 'sage-42.webp'],
  [20, '照心', '心潮的陪行者', '1971 — 在世', 'mind', 'original', 'sage-20.webp'],
  [40, '抚波', '和议暗礁的照见者', '', 'mind', 'original', 'sage-40.webp'],
  [53, '觉序', '认知迷潮的校镜者', '1875 — 1961', 'mind', 'original', 'sage-53.webp'],
  [54, '浮光', '幽光探潮的试错者', '', 'mind', 'original', 'sage-54.webp'],
  [37, '共鸣', '警潮共语的译声者', '1856 — 1939', 'mind', 'original', 'sage-37.webp'],
  [36, '习潮', '习惯的拆步者', '1821 — 1881', 'mind', 'original', 'sage-36.webp'],
  [27, '启墨', '问学初帆的启蒙者', '', 'nurture', 'original', 'sage-27.webp'],
  [49, '观澜', '长效求学的追踪者', '', 'nurture', 'original', 'sage-49.webp'],
  [48, '拓野', '远航出发水道的护航者', '', 'nurture', 'original', 'sage-48.webp'],
  [26, '童汐', '幼潮异径的守护者', '', 'nurture', 'original', 'sage-26.webp'],
  [24, '引航', '择路岔潮的领航者', '1712 — 1778', 'nurture', 'original', 'sage-24.webp'],
  [32, '砺行', '水岸工坊的践行者', '', 'nurture', 'original', 'sage-32.webp'],
  [17, '穹观', '观星礁台的解释给出者', '1879 — 1955', 'phenomena', 'original', 'sage-17.webp'],
  [38, '算渊', '算式滩石的形式给出者', '1867 — 1934', 'phenomena', 'original', 'sage-38.webp'],
  [35, '生禾', '水草林边的生态画图者', '1809 — 1882', 'phenomena', 'original', 'sage-35.webp'],
  [34, '悬壶', '疗伤棚里的医者', '1791 — 1867', 'phenomena', 'original', 'sage-34.webp'],
  [33, '织渊', '环流岔口的画回路者', '', 'phenomena', 'original', 'sage-33.webp'],
  [18, '求证', '试航浅滩的检验设计者', '1643 — 1727', 'phenomena', 'original', 'sage-18.webp'],
  [16, '镇海', '责任与追问权的设计者', '181 — 234', 'order', 'original', 'sage-16.webp'],
  [30, '衡川', '程序与救济的检查者', '', 'order', 'original', 'sage-30.webp'],
  [58, '群汐', '水道边点名例外的人', '161 — 223', 'order', 'original', 'sage-58.webp'],
  [52, '溯年', '可证因果的重建者', '155 — 220', 'order', 'original', 'sage-52.webp'],
  [31, '观俗', '异俗滩头的问礼者', '前231 — 前196', 'order', 'original', 'sage-31.webp'],
  [57, '合纵', '和议渡口的摆筹码者', '前256 — 前195', 'order', 'original', 'sage-57.webp'],
  [39, '浮墨', '画室里的形象刻画者', '1881 — 1936', 'inspiration', 'original', 'sage-39.webp'],
  [22, '弦歌', '弦潮废墟边的先听者', '1818 — 1883', 'inspiration', 'original', 'sage-22.webp'],
  [29, '织梦', '叙事渡口的换讲述者', '1084 — 1155', 'inspiration', 'original', 'sage-29.webp'],
  [28, '传声', '八海急讯岔口的核声者', '701 — 762', 'inspiration', 'original', 'sage-28.webp'],
  [14, '百炼', '工艺实用工坊的把关者', '前259 — 前210', 'inspiration', 'original', 'sage-14.webp'],
  [64, '鉴光', '新美之潮展厅的细节者', '', 'inspiration', 'original', 'sage-64.webp'],
  [51, '机澜', '智潮码头机房的守界者', '1964 — 在世', 'future', 'original', 'sage-51.webp'],
  [19, '预潮', '观测棚的并排情景者', '1955 — 2011', 'future', 'original', 'sage-19.webp'],
  [45, '破界', '工棚的可行性判定者', '1916 — 2001', 'future', 'original', 'sage-45.webp'],
  [44, '远游', '未知海路的实地取证者', '1912 — 1954', 'future', 'original', 'sage-44.webp'],
  [43, '深渊之眼', '观潮台上的透明头鱼', '1903 — 1957', 'future', 'original', 'sage-43.webp'],
  [65, '古鳞', '古图修订的旧档守痕者', '', 'future', 'original', 'sage-65.webp'],
];

export function createSageDirectory(total = SAGE_SEEDS.length): SageDirectoryFixture {
  const sages: SageFixture[] = SAGE_SEEDS.slice(0, total).map(
    ([id, name, title, lifeLabel, seaGroup, characterType, file]) => ({
      id,
      name,
      title,
      lifeLabel,
      portraitUrl: `assets/portraits/${file}`,
      welcome: '你好。',
      questions: ['一', '二', '三'],
      status: 'online',
      seaGroup,
      characterType,
    }),
  );
  return { total, sages };
}

export const QUOTA_VIEWER: ViewerFixture = { authed: true, balanceFish: 20 };
export const GUEST_VIEWER: ViewerFixture = { authed: false, guestRemaining: 3 };
