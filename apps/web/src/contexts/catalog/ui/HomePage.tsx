import { useEffect, useState, type ReactNode } from 'react';
import { useNavigate } from 'react-router';
import logoUrl from '../../../../../../design/source/assets/lunyu-logo.png';
import { BalanceBadge, GuestBar, useViewer } from '../../account/ui';
import { isQuotaInsufficient } from '../../account/domain/viewer';
import { AppBar } from '../../../ui';
import { pickSagesByIds } from '../domain/directory';
import { RoundTableCard } from './RoundTableCard';
import { ROUNDTABLE_SEAT_IDS } from './roundtableSeats';
import { SageWall } from './SageWall';
import { useSageDirectory } from './useSageDirectory';
import { lastConversationPath, readLastConversation } from '../../conversation/ui/lastConversation';
import { TopUpDrawer } from '../../wallet/ui';

const WALL_FIRST_SCREEN = 12;
const FIRST_SCREEN_SKELETONS = 9;
const UNAVAILABLE_NOTICE_MS = 2400;

function WallLoading() {
  return (
    <>
      <p className="ly-section__label">智者墙在加载</p>
      <div className="ly-wall" aria-busy="true">
        {Array.from({ length: FIRST_SCREEN_SKELETONS }, (_, index) => (
          <div className="ly-sage" key={index}>
            <span className="ly-skeleton ly-skeleton--circle is-breathing" />
            <span className="ly-skeleton ly-skeleton--line ly-skeleton--name" />
          </div>
        ))}
      </div>
    </>
  );
}

function WallNotice({
  title,
  message,
  actions,
  alert = false,
}: {
  title: string;
  message: string;
  actions: ReactNode;
  alert?: boolean;
}) {
  return (
    <div className="ly-notice" role={alert ? 'alert' : undefined}>
      <h3 className="ly-notice__title">{title}</h3>
      <p className="ly-notice__text">{message}</p>
      <div className="ly-notice__actions">{actions}</div>
    </div>
  );
}

export function HomePage() {
  const navigate = useNavigate();
  const viewer = useViewer();
  const directory = useSageDirectory();
  const [expanded, setExpanded] = useState(false);
  const [notice, setNotice] = useState<{ id: number; text: string } | null>(null);
  const [topUpOpen, setTopUpOpen] = useState(false);

  useEffect(() => {
    if (notice === null) return;
    const timer = window.setTimeout(() => {
      setNotice(null);
    }, UNAVAILABLE_NOTICE_MS);
    return () => {
      window.clearTimeout(timer);
    };
  }, [notice]);

  const data = directory.data;
  const sages = data?.sages ?? [];
  const seats = pickSagesByIds(sages, ROUNDTABLE_SEAT_IDS);
  const quotaInsufficient = isQuotaInsufficient(viewer);
  const guest = viewer !== null && !viewer.authed ? viewer : null;
  const hasDirectory = data !== undefined && sages.length > 0;
  const stale = directory.isError && sages.length > 0;
  // 没进过聊天就没有上次的会话，这个出口不出现。
  const lastConversation = readLastConversation();
  const visibleSages = expanded ? sages : sages.slice(0, WALL_FIRST_SCREEN);

  const reload = () => {
    void directory.refetch();
  };

  const toggleExpanded = () => {
    setExpanded((value) => !value);
  };

  const openCompose = () => {
    if (quotaInsufficient) {
      setTopUpOpen(true);
      return;
    }
    void navigate('/group/new');
  };

  const showUnavailable = () => {
    setNotice({ id: Date.now(), text: '这位智者暂时不在' });
  };

  return (
    <div className="app">
      <AppBar title="论鱼" logoSrc={logoUrl} right={<BalanceBadge viewer={viewer} />} />
      <div className="scroll" role="main">
        <div className="ly-page">
          <section className="ly-home__hero">
            <h1 className="ly-home__title">把最伟大的头脑请到同一张桌前</h1>
            <p className="ly-home__lede">43 位智者。一对一深聊用来想清楚，多智者同桌用来看全面。</p>
          </section>

          <button
            className={quotaInsufficient ? 'ly-ask is-dashed' : 'ly-ask'}
            type="button"
            onClick={openCompose}
          >
            <span className="ly-ask__text">
              {quotaInsufficient ? '鱼元用完了，补额后可以继续' : '先写一句你想聊的话题'}
            </span>
            <span className="ly-ask__arrow">
              <svg className="od-icon" viewBox="0 0 20 20" aria-hidden="true" focusable="false">
                <path d="M8 4.5 13.5 10 8 15.5" />
              </svg>
            </span>
          </button>

          {guest === null ? null : (
            <GuestBar text={`还可免费体验 ${String(guest.guestRemaining)} 次`} />
          )}

          <RoundTableCard
            seats={seats}
            quotaInsufficient={quotaInsufficient}
            onStart={openCompose}
          />

          <section className="ly-section">
            {hasDirectory && data !== undefined ? (
              <div className="ly-section__head">
                <h2 className="ly-section__title">今天想和谁论见</h2>
                <button
                  className="ly-section__more"
                  type="button"
                  aria-expanded={expanded}
                  onClick={toggleExpanded}
                >
                  {expanded ? '收起' : `全部 ${String(data.total)} 位`}
                </button>
              </div>
            ) : null}

            {directory.isPending ? <WallLoading /> : null}

            {directory.isError ? (
              stale ? (
                <>
                  <WallNotice
                    alert
                    title="智者名单没取到"
                    message="网络断了。上一次看到的一批还在，点重试再取一次。"
                    actions={
                      <>
                        <button className="ly-btn ly-btn--ghost" type="button" onClick={reload}>
                          重试
                        </button>
                        {lastConversation === null ? null : (
                          <button
                            className="ly-btn ly-btn--quiet"
                            type="button"
                            onClick={() => {
                              void navigate(lastConversationPath(lastConversation));
                            }}
                          >
                            先聊上次的
                          </button>
                        )}
                      </>
                    }
                  />
                  <SageWall sages={visibleSages} stale onUnavailable={showUnavailable} />
                </>
              ) : (
                <WallNotice
                  alert
                  title="智者名单没取到"
                  message="网络断了。点重试再取一次。"
                  actions={
                    <button className="ly-btn ly-btn--ghost" type="button" onClick={reload}>
                      重试
                    </button>
                  }
                />
              )
            ) : null}

            {directory.isSuccess && sages.length === 0 ? (
              <WallNotice
                title="智者还没到位"
                message="这一批没有可论见的智者。稍后再来，或者先自己写一句话题开一场圆桌。"
                actions={
                  <button className="ly-btn ly-btn--ghost" type="button" onClick={reload}>
                    重新载入
                  </button>
                }
              />
            ) : null}

            {directory.isSuccess && sages.length > 0 ? <SageWall sages={visibleSages} /> : null}
          </section>

          <footer className="ly-foot">
            内容由模型生成
            <br />
            Copyright © 2026 论鱼{'　'}沪ICP备2026017465号-2X
          </footer>
        </div>
      </div>
      {notice === null ? null : (
        <div className="toast" role="alert">
          {notice.text}
        </div>
      )}
      {topUpOpen ? (
        <TopUpDrawer
          onClose={() => {
            setTopUpOpen(false);
          }}
        />
      ) : null}
    </div>
  );
}
