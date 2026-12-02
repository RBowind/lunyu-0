import { formatFish, type Balance } from '../domain/balance';

export function BalanceBadge({ balance }: { balance: Balance }) {
  if (balance.kind === 'guest') {
    return (
      <span className="ly-balance">
        <span>—</span>
      </span>
    );
  }

  return (
    <span className="ly-balance">
      <span>{formatFish(balance.fish)}</span>
      <span className="ly-balance__unit">鱼元</span>
    </span>
  );
}
