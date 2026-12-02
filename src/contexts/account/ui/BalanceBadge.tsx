import { formatFish } from '../domain/balance';
import { FISH_PER_ANSWER, type Viewer } from '../domain/viewer';

export function BalanceBadge({ viewer }: { viewer: Viewer }) {
  if (!viewer.authed) {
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
