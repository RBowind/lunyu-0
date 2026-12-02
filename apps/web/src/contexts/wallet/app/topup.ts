export type TopUpKind = 'invite' | 'redeem';

export type TopUpResult = {
  readonly amountFish: number;
  readonly balanceFish: number;
  readonly kind: TopUpKind;
};

export type TopUpErrorCode =
  | 'invalid'
  | 'used'
  | 'rate-limited'
  | 'unauthenticated'
  | 'unavailable'
  | 'invalid-response'
  | 'network';

export class TopUpError extends Error {
  readonly code: TopUpErrorCode;

  constructor(code: TopUpErrorCode, message: string) {
    super(message);
    this.name = 'TopUpError';
    this.code = code;
  }
}

// 补额只走邀请码与兑换码，失败原因原样带回抽屉里显示。
export type TopUpPort = {
  redeem(code: string, signal: AbortSignal): Promise<TopUpResult>;
};

export function topUpErrorMessage(error: unknown): string {
  if (!(error instanceof TopUpError)) return '没兑换成功，再试一次';
  switch (error.code) {
    case 'invalid':
      return '这个码不对，或已经作废';
    case 'used':
      return '这个码已经用过了';
    case 'rate-limited':
      return '试得太频繁了，稍等一会儿再试';
    case 'unauthenticated':
      return '登录后才能兑换';
    case 'network':
      return '网络断了，再试一次';
    case 'unavailable':
    case 'invalid-response':
      return '没兑换成功，再试一次';
  }
}
