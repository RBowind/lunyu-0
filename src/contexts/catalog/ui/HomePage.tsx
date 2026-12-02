import logoUrl from '../../../../design/source/assets/lunyu-logo.png';
import { BalanceBadge, useBalance } from '../../account/ui';
import { AppBar } from '../../../ui';
import { pickSagesByIds } from '../domain/directory';
import { RoundTableCard } from './RoundTableCard';
import { ROUNDTABLE_SEAT_IDS } from './roundtableSeats';
import { SageWall } from './SageWall';
import { useSageDirectory } from './useSageDirectory';

const WALL_FIRST_SCREEN = 12;
const FIRST_SCREEN_SKELETONS = 9;

function WallLoading() {
  return (
    <div className="ly-wall" aria-busy="true">
      <span className="ly-visually-hidden" role="status">
        智者墙在加载
      </span>
      {Array.from({ length: FIRST_SCREEN_SKELETONS }, (_, index) => (
        <span className="ly-skeleton ly-skeleton--circle" key={index} />
      ))}
    </div>
  );
}

function WallProblem({
  title,
  message,
  action,
  onAction,
}: {
  title: string;
  message: string;
  action: string;
  onAction: () => void;
}) {
  return (
    <div className="ly-notice" role="alert">
      <h3 className="ly-notice__title">{title}</h3>
      <p className="ly-notice__text">{message}</p>
      <div className="ly-notice__actions">
        <button className="ly-btn ly-btn--ghost" type="button" onClick={onAction}>
          {action}
        </button>
      </div>
    </div>
  );
}

export function HomePage() {
  const balance = useBalance();
  const directory = useSageDirectory();
  const sages = directory.data?.sages ?? [];
  const seats = pickSagesByIds(sages, ROUNDTABLE_SEAT_IDS);
  const firstScreen = sages.slice(0, WALL_FIRST_SCREEN);

  const reload = () => {
    void directory.refetch();
  };

  return (
    <div className="app">
      <AppBar title="论鱼" logoSrc={logoUrl} right={<BalanceBadge balance={balance} />} />
      <div className="scroll">
        <div className="ly-page">
          <section className="ly-home__hero">
            <h1 className="ly-home__title">把最伟大的头脑请到同一张桌前</h1>
            <p className="ly-home__lede">43 位智者。一对一深聊用来想清楚，多智者同桌用来看全面。</p>
          </section>

          {/* 输入位与圆桌主行动的跳转属于议题 10，本轮只落主态。 */}
          <button className="ly-ask" type="button">
            <span className="ly-ask__text">先写一句你想聊的话题</span>
            <span className="ly-ask__arrow">
              <svg className="od-icon" viewBox="0 0 20 20" aria-hidden="true" focusable="false">
                <path d="M8 4.5 13.5 10 8 15.5" />
              </svg>
            </span>
          </button>

          <RoundTableCard seats={seats} />

          <section className="ly-section">
            <div className="ly-section__head">
              <h2 className="ly-section__title">今天想和谁论见</h2>
              {directory.data === undefined ? null : (
                // 墙内展开与其余五态属于议题 04。
                <button className="ly-section__more" type="button">
                  全部 {directory.data.total} 位
                </button>
              )}
            </div>

            {directory.isPending ? <WallLoading /> : null}
            {directory.isError ? (
              <WallProblem
                title="智者名单没取到"
                message="网络断了。点重试再取一次。"
                action="重试"
                onAction={reload}
              />
            ) : null}
            {directory.isSuccess && sages.length === 0 ? (
              <WallProblem
                title="智者还没到位"
                message="名单是空的。重新载入一次试试。"
                action="重新载入"
                onAction={reload}
              />
            ) : null}
            {directory.isSuccess && sages.length > 0 ? <SageWall sages={firstScreen} /> : null}
          </section>

          <footer className="ly-foot">
            内容由模型生成
            <br />
            Copyright © 2026 论鱼{'　'}沪ICP备2026017465号-2X
          </footer>
        </div>
      </div>
    </div>
  );
}
