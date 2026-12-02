import { type TopUpError, type TopUpPort, type TopUpResult } from '../contexts/wallet/app/topup';

export type StaticTopUpPort = TopUpPort & {
  setResult(next: TopUpResult): void;
  setError(next: TopUpError): void;
  readonly calls: string[];
};

export function createStaticTopUpPort(initial?: TopUpResult): StaticTopUpPort {
  let result: TopUpResult = initial ?? {
    amountFish: 50_000,
    balanceFish: 59_960,
    kind: 'invite',
  };
  let failure: TopUpError | undefined;
  const calls: string[] = [];
  return {
    calls,
    setResult(next) {
      result = next;
      failure = undefined;
    },
    setError(next) {
      failure = next;
    },
    redeem(code) {
      calls.push(code);
      if (failure !== undefined) return Promise.reject(failure);
      return Promise.resolve(result);
    },
  };
}
