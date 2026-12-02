import type { Sage } from '../domain/sage';
import { resolvePortrait } from './portraitAssets';
import { ROUNDTABLE_DEMO_PORTRAIT_URLS, ROUNDTABLE_SEAT_IDS } from './roundtableSeats';

export function RoundTableCard({
  seats,
  quotaInsufficient = false,
}: {
  seats: readonly Sage[];
  quotaInsufficient?: boolean;
}) {
  const portraits =
    seats.length > 0
      ? seats.map((sage) => resolvePortrait(sage.portraitUrl))
      : ROUNDTABLE_DEMO_PORTRAIT_URLS.map((portraitUrl) => resolvePortrait(portraitUrl));
  const seatCount = seats.length > 0 ? seats.length : ROUNDTABLE_SEAT_IDS.length;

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
        {quotaInsufficient ? <p className="ly-table__note">鱼元用完了，补额后可以继续</p> : null}
        <div className="ly-table__foot">
          {/* 提题页与补额抽屉分别属于议题 10、议题 14 之后的额度议题，本轮只落按钮与文案。 */}
          <button className="ly-btn ly-btn--primary" type="button">
            {quotaInsufficient ? '补额' : '组一场'}
          </button>
        </div>
      </div>
    </section>
  );
}
