import type { Sage } from '../domain/sage';
import { resolvePortrait } from './portraitAssets';
import { ROUNDTABLE_SEAT_COUNT } from './roundtableSeats';

export function RoundTableCard({
  seats,
  quotaInsufficient = false,
  onStart,
}: {
  seats: readonly Sage[];
  quotaInsufficient?: boolean;
  onStart?: () => void;
}) {
  const portraits = seats.map((sage) => resolvePortrait(sage.portraitUrl));
  const seatCount = ROUNDTABLE_SEAT_COUNT;

  return (
    <section className="ly-table">
      <div className="ly-table__edge" />
      <div className="ly-table__card">
        <h3 className="ly-table__kicker">开一场圆桌</h3>
        <div className="ly-seats">
          <div className="ly-seats__stack">
            {portraits.map((portrait, index) =>
              portrait === undefined ? null : (
                <img key={index} src={portrait} alt="" width={34} height={34} />
              ),
            )}
          </div>
          <span className="ly-seats__count">阵容 {seatCount} 位</span>
        </div>
        <p className="ly-table__note">八海各一位</p>
        {quotaInsufficient ? <p className="ly-table__note">鱼元用完了，补额后可以继续</p> : null}
        <div className="ly-table__foot">
          <button className="ly-btn ly-btn--primary" type="button" onClick={onStart}>
            {quotaInsufficient ? '补额' : '组一场'}
          </button>
        </div>
      </div>
    </section>
  );
}
