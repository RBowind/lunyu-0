import type { Sage } from './sage';

export const characterTypes = ['human', 'original'] as const;

export type CharacterType = (typeof characterTypes)[number];

export type SeaGroupKey =
  | 'human_sages'
  | 'origin'
  | 'creation'
  | 'mind'
  | 'nurture'
  | 'phenomena'
  | 'order'
  | 'inspiration'
  | 'future';

export type SeaGroup = {
  readonly key: SeaGroupKey;
  readonly order: number;
  readonly label: string;
  readonly labelEn: string;
  readonly type: CharacterType;
  readonly description: string;
  readonly descriptionEn: string;
  readonly seats: number;
};

export const SEA_GROUPS = [
  {
    key: 'human_sages',
    order: 0,
    label: '濠梁圣哲',
    labelEn: 'Sages of the Hao',
    type: 'human',
    description: '人类文明的源头活水',
    descriptionEn: 'The living source of human civilization',
    seats: 6,
  },
  {
    key: 'origin',
    order: 1,
    label: '原初之海',
    labelEn: 'Sea of Origin',
    type: 'original',
    description: '思想本源与哲学根基',
    descriptionEn: 'First principles and the roots of philosophy',
    seats: 6,
  },
  {
    key: 'creation',
    order: 2,
    label: '造物之海',
    labelEn: 'Sea of Creation',
    type: 'original',
    description: '财富创造与商业经营',
    descriptionEn: 'Wealth creation and the craft of business',
    seats: 6,
  },
  {
    key: 'mind',
    order: 3,
    label: '心灵之海',
    labelEn: 'Sea of Mind',
    type: 'original',
    description: '心理洞察与心灵疗愈',
    descriptionEn: 'Psychological insight and inner healing',
    seats: 6,
  },
  {
    key: 'nurture',
    order: 4,
    label: '育生之海',
    labelEn: 'Sea of Nurture',
    type: 'original',
    description: '教育成长与生命滋养',
    descriptionEn: 'Education, growth and the nourishing of life',
    seats: 6,
  },
  {
    key: 'phenomena',
    order: 5,
    label: '万象之海',
    labelEn: 'Sea of Phenomena',
    type: 'original',
    description: '科学探索与自然万物',
    descriptionEn: 'Scientific inquiry and the natural world',
    seats: 6,
  },
  {
    key: 'order',
    order: 6,
    label: '秩序之海',
    labelEn: 'Sea of Order',
    type: 'original',
    description: '制度治理与社会秩序',
    descriptionEn: 'Institutions, governance and social order',
    seats: 6,
  },
  {
    key: 'inspiration',
    order: 7,
    label: '灵感之海',
    labelEn: 'Sea of Inspiration',
    type: 'original',
    description: '文艺创作与审美灵感',
    descriptionEn: 'Artistic creation and aesthetic inspiration',
    seats: 6,
  },
  {
    key: 'future',
    order: 8,
    label: '未来之海',
    labelEn: 'Sea of Future',
    type: 'original',
    description: '科技前沿与未来想象',
    descriptionEn: 'Frontier technology and imagined futures',
    seats: 6,
  },
] as const satisfies readonly SeaGroup[];

export const SEA_GROUP_NUMERALS = ['零', '一', '二', '三', '四', '五', '六', '七', '八'] as const;

const seaGroupKeys = new Set<string>(SEA_GROUPS.map((group) => group.key));

export function isSeaGroupKey(value: unknown): value is SeaGroupKey {
  return typeof value === 'string' && seaGroupKeys.has(value);
}

export type SeaGroupSection = {
  readonly group: SeaGroup;
  readonly sages: readonly Sage[];
};

export function groupSagesBySea(sages: readonly Sage[]): readonly SeaGroupSection[] {
  return SEA_GROUPS.map((group) => ({
    group,
    sages: sages.filter((sage) => sage.seaGroup === group.key),
  }));
}
