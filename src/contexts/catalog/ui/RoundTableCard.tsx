import type { Sage } from '../domain/sage';
import { resolvePortrait } from './portraitAssets';

export function RoundTableCard({ seats }: { seats: readonly Sage[] }) {
  return (
    <section className="ly-table">
      <div className="ly-table__edge" />
      <div className="ly-table__card">
        <h3 className="ly-table__kicker">开一场圆桌</h3>
        <div className="ly-seats">
          <div className="ly-seats__stack">
            {seats.map((sage) => {
              const portrait = resolvePortrait(sage.portraitUrl);
              return portrait === undefined ? null : (
                <img key={sage.id} src={portrait} alt="" width={34} height={34} />
              );
            })}
          </div>
          <span className="ly-seats__count">阵容 {seats.length} 位</span>
        </div>
        <div className="ly-table__foot">
          {/* 提题页与群聊入口属于议题 10。 */}
          <button className="ly-btn ly-btn--primary" type="button">
            组一场
          </button>
        </div>
      </div>
    </section>
  );
}
