import type { Balance } from '../domain/balance';

export type BalanceReader = {
  read(): Balance;
};
