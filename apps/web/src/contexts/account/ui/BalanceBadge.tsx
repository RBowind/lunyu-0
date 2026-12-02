import { formatFish } from '../domain/balance';
import { FISH_PER_ANSWER, type Viewer } from '../domain/viewer';

// viewer 为 null 表示还没取到，余额位显示「—」，不先当游客也不先显示额度。
export function BalanceBadge({ viewer }: { viewer: Viewer | null }) {
  if (viewer === null || !viewer.authed) {
    return (
      <span className="ly-balance">
        <span>—</span>
        <span className="ly-balance__unit">鱼元</span>
      </span>
    );
  }

  const className = viewer.balanceFish < FISH_PER_ANSWER ? 'ly-balance is-low' : 'ly-balance';
  return (
    <span className={className}>
      <span>{formatFish(viewer.balanceFish)}</span>
      <span className="ly-balance__unit">鱼元</span>
    </span>
  );
}
