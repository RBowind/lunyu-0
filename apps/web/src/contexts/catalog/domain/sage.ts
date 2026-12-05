import type { CharacterType, SeaGroupKey } from './seaGroups';

export const sageStatuses = ['online', 'offline'] as const;

export type SageStatus = (typeof sageStatuses)[number];

export type Sage = {
  readonly id: number;
  readonly name: string;
  readonly title: string;
  readonly lifeLabel: string;
  readonly portraitUrl: string;
  readonly welcome: string;
  readonly questions: readonly string[];
  readonly status: SageStatus;
  readonly seaGroup: SeaGroupKey;
  readonly characterType: CharacterType;
};

export type SageDirectory = {
  readonly total: number;
  readonly sages: readonly Sage[];
};
