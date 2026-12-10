import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { Navigate, useLocation, useParams } from 'react-router';
import { GuestBar, ProfileDialog, useRefreshViewer, useSignIn, useViewer } from '../../account/ui';
import { guestChatBarText, isQuotaInsufficient } from '../../account/domain/viewer';
import { useSageDirectory } from '../../catalog/ui/useSageDirectory';
import { mergeMessagePages } from '../app/conversation';
import { resolvePortrait } from '../../catalog/ui/portraitAssets';
import type { Sage } from '../../catalog/domain/sage';
import type { Message } from '../domain/message';
import type { SeatAssignment } from '../domain/streamEvent';
import { ConversationAppBar } from './ConversationAppBar';
import { useConversationMessages } from './useConversation';
import { QuotaComposer, QuotaDialog } from './QuotaDialog';
import { TopUpDrawer } from '../../wallet/ui';
import { GuestExhaustedDialog } from './GuestExhaustedDialog';
import { rememberConversation } from './lastConversation';
import { useGroupRound, type GroupTurn } from './useGroupRound';

const COMPOSER_PLACEHOLDER = '追问，或 @ 一位智者';
// 输入框与发送按钮不能同名：输入框说明要写什么，按钮说明按下去做什么。
const COMPOSER_LABEL = '说点什么';
const EMPTY_HINT = '先写一句再发送';
const MATCH_EMPTY_MESSAGE = '这一批没有可论见的智者';
const MATCHING_TEXT = '正在按话题匹配阵容';
const ROSTER_LIVE = '正在论见';
const ROSTER_SOURCE = '九个海域中，八海各一位';
const GROUP_SEATS = 8;
const MENTION_TITLE = '点名一位智者';
const MENTION_TEXT = '只有被点到的一位接过这一问，阵容不变。';
const MAX_INPUT = 1000;
const CUT_INLINE_TEXT = '他的部分已经保留。可以让下一位接着说，也可以只重试他。';
// 距顶 80px 内取更早一页：触屏滑动到底，键盘与读屏用线程顶部的按钮。
const EARLIER_TRIGGER_PX = 80;

// 同一会话的自动开桌只跑一次，避免开发态重复挂载时重复开轮。
const autoStartedConversations = new Set<string>();

function SendIcon() {
  return (
    <svg className="od-icon" viewBox="0 0 20 20" aria-hidden="true" focusable="false">
      <path d="M10 16.5v-13M5.5 8 10 3.5 14.5 8" />
    </svg>
  );
}

function StopIcon() {
  return (
    <svg className="od-icon" viewBox="0 0 20 20" aria-hidden="true" focusable="false">
      <rect x="6" y="6" width="8" height="8" rx="1.5" />
    </svg>
  );
}

function AtIcon() {
  return (
    <svg className="od-icon" viewBox="0 0 20 20" aria-hidden="true" focusable="false">
      <circle cx="10" cy="10" r="2" />
      <path d="M12 10v2.2a2.3 2.3 0 0 0 4.6 0V10a6.6 6.6 0 1 0-2.6 5.2" />
    </svg>
  );
}

function MatchingRoster() {
  return (
    <div className="ly-roster">
      <span className="ly-roster__placeholder" aria-hidden="true">
        {Array.from({ length: GROUP_SEATS }, (_, index) => (
          <span key={index} />
        ))}
      </span>
      <span className="ly-roster__text">{MATCHING_TEXT}</span>
      <span className="ly-roster__source">{ROSTER_SOURCE}</span>
    </div>
  );
}

function Roster({ seats, live }: { seats: readonly SeatAssignment[]; live: boolean }) {
  const directory = useSageDirectory();
  const sages = directory.data?.sages ?? [];
  if (seats.length === 0) return null;
  return (
    <div className="ly-roster">
      <span className="ly-roster__stack">
        {seats.map((seat) => {
          const sage = sages.find((item) => item.id === seat.sageId);
          const portrait = resolvePortrait(
            sage === undefined
              ? `assets/portraits/sage-${String(seat.sageId)}.webp`
              : sage.portraitUrl,
          );
          return portrait === undefined ? null : (
            <img key={seat.seat} src={portrait} alt="" width={26} height={26} />
          );
        })}
      </span>
      <span className="ly-roster__count">
        阵容 <b>{seats.length}</b> 位
      </span>
      {live ? <span className="ly-roster__state">{ROSTER_LIVE}</span> : null}
      <span className="ly-roster__source">{ROSTER_SOURCE}</span>
    </div>
  );
}

function CutInline({ onRetry, onNext }: { onRetry: () => void; onNext: () => void }) {
  return (
    <div className="ly-inline">
      <p className="ly-inline__title">这一位没说完</p>
      <p className="ly-inline__text">{CUT_INLINE_TEXT}</p>
      <div className="ly-inline__actions">
        <button className="ly-btn ly-btn--ghost" type="button" onClick={onRetry}>
          重试他
        </button>
        <button className="ly-btn ly-btn--quiet" type="button" onClick={onNext}>
          让下一位接着
        </button>
      </div>
    </div>
  );
}

function GroupTurnView({
  sage,
  seat,
  content,
  status,
  inline,
}: {
  sage: Sage | undefined;
  seat: number;
  content: string;
  status: Message['status'];
  inline?: ReactNode;
}) {
  const portrait = sage === undefined ? undefined : resolvePortrait(sage.portraitUrl);
  const speaking = status === 'speaking';
  const cut = status === 'cut';
  const label = speaking
    ? '正在说'
    : status === 'thinking'
      ? '思考中'
      : cut
        ? '这一位没说完'
        : null;
  return (
    <article className={`ly-turn${speaking ? ' is-speaking' : ''}${cut ? ' is-cut' : ''}`}>
      <div className="ly-turn__head">
        {portrait === undefined ? (
          <span className="ly-turn__portrait" aria-hidden="true" />
        ) : (
          <img className="ly-turn__portrait" src={portrait} alt="" width={30} height={30} />
        )}
        <span className="ly-turn__name">{sage?.name ?? `第 ${String(seat)} 位`}</span>
        {sage === undefined ? null : <span className="ly-turn__life">{sage.lifeLabel}</span>}
        {label === null ? null : (
          <span className={`ly-turn__state${speaking ? ' is-speaking' : ''}`}>{label}</span>
        )}
      </div>
      <div className="ly-turn__body">
        {content}
        {speaking ? <span className="ly-cursor" /> : null}
      </div>
      {inline}
    </article>
  );
}

// 点名浮层只列当轮阵容：在这一轮里说过话的智者，不重选、不新增。
function MentionSheet({
  seats,
  sages,
  onPick,
  onClose,
}: {
  seats: readonly SeatAssignment[];
  sages: ReadonlyMap<number, Sage>;
  onPick: (seat: SeatAssignment) => void;
  onClose: () => void;
}) {
  return (
    <dialog className="od-dialog od-dialog--sheet" open aria-labelledby="ly-mention-title">
      <div className="backdrop" />
      <div className="sheet">
        <h2 className="ly-sheet__title" id="ly-mention-title">
          {MENTION_TITLE}
        </h2>
        <p className="ly-sheet__text">{MENTION_TEXT}</p>
        <div className="ly-wall ly-mention__wall">
          {seats.map((seat) => {
            const sage = sages.get(seat.sageId);
            const portrait = resolvePortrait(
              sage === undefined
                ? `assets/portraits/sage-${String(seat.sageId)}.webp`
                : sage.portraitUrl,
            );
            return (
              <button
                key={seat.seat}
                className="ly-sage"
                type="button"
                onClick={() => {
                  onPick(seat);
                }}
              >
                {portrait === undefined ? (
                  <span className="ly-sage__portrait" aria-hidden="true" />
                ) : (
                  <img className="ly-sage__portrait" src={portrait} alt="" width={76} height={76} />
                )}
                <span className="ly-sage__name">{sage?.name ?? `第 ${String(seat.seat)} 位`}</span>
              </button>
            );
          })}
        </div>
        <div className="ly-sheet__actions">
          <button className="ly-btn ly-btn--quiet" type="button" onClick={onClose}>
            取消
          </button>
        </div>
      </div>
    </dialog>
  );
}

function MineTurn({ content }: { content: string }) {
  return (
    <div className="ly-mine">
      <div className="ly-mine__bubble">{content}</div>
    </div>
  );
}

function ThreadSkeleton({ banner }: { banner?: ReactNode }) {
  return (
    <div className="scroll">
      {banner}
      <div className="ly-thread" aria-busy="true">
        <p className="ly-notice__text" style={{ margin: '0 0 8px' }}>
          历史记录在加载
        </p>
        {[0, 1].map((index) => (
          <div className="ly-turn" key={index}>
            <div className="ly-turn__head">
              <span className="ly-skeleton ly-skeleton--circle" style={{ width: 30, height: 30 }} />
              <span className="ly-skeleton ly-skeleton--line" style={{ width: 88 }} />
            </div>
            <div
              className="ly-skeleton ly-skeleton--line"
              style={{ margin: '12px 0 0 42px', width: '82%' }}
            />
          </div>
        ))}
      </div>
    </div>
  );
}

function Notice({
  title,
  message,
  actionLabel,
  onAction,
}: {
  title: string;
  message?: string;
  actionLabel?: string;
  onAction?: () => void;
}) {
  return (
    <div className="ly-notice" role="alert">
      <h3 className="ly-notice__title">{title}</h3>
      {message === undefined ? null : <p className="ly-notice__text">{message}</p>}
      {actionLabel !== undefined && onAction !== undefined ? (
        <div className="ly-notice__actions">
          <button className="ly-btn ly-btn--ghost" type="button" onClick={onAction}>
            {actionLabel}
          </button>
        </div>
      ) : null}
    </div>
  );
}

function deriveSeats(items: readonly Message[]): readonly SeatAssignment[] | null {
  const seats = new Map<number, number>();
  for (const message of items) {
    if (message.role === 'sage' && message.sageId !== null && !seats.has(message.sageId)) {
      seats.set(message.sageId, seats.size + 1);
    }
  }
  if (seats.size === 0) return null;
  return [...seats.entries()].map(([sageId, seat]) => ({ seat, sageId }));
}

function readInitialTopic(state: unknown): string | undefined {
  if (typeof state !== 'object' || state === null) return undefined;
  const topic = (state as { topic?: unknown }).topic;
  return typeof topic === 'string' && topic.trim() !== '' ? topic : undefined;
}

export function GroupChatPage() {
  const params = useParams();
  const conversationId = params.id;
  const location = useLocation();
  const initialTopic = readInitialTopic(location.state);
  const directory = useSageDirectory();
  const messages = useConversationMessages(conversationId);

  // 首页错误态靠这条记录回上次的圆桌；只记最近一次，不攒历史。
  useEffect(() => {
    if (conversationId === undefined) return;
    rememberConversation({ kind: 'group', conversationId });
  }, [conversationId]);
  const refetchMessages = messages.refetch;
  const refreshViewer = useRefreshViewer();
  // 一轮的条数攒到轮末才结算，流式过程中余额不动。
  const onSettled = useCallback(async () => {
    await Promise.all([refetchMessages(), refreshViewer()]);
  }, [refetchMessages, refreshViewer]);

  const [quotaExhausted, setQuotaExhausted] = useState(false);
  const [topUpOpen, setTopUpOpen] = useState(false);
  const onQuotaExhausted = useCallback(() => {
    setQuotaExhausted(true);
  }, []);
  const [guestExhausted, setGuestExhausted] = useState(false);
  const onGuestExhausted = useCallback(() => {
    setGuestExhausted(true);
  }, []);
  const persisted = useMemo(() => mergeMessagePages(messages.data?.pages ?? []), [messages.data]);
  const persistedSeats = useMemo(() => deriveSeats(persisted), [persisted]);
  const { state, send, retry, retrySeat, nextSeat, stop } = useGroupRound({
    conversationId,
    seats: persistedSeats,
    onSettled,
    onQuotaExhausted,
    onGuestExhausted,
  });
  const [draft, setDraft] = useState('');
  const [hint, setHint] = useState<string | null>(null);
  const [mentionOpen, setMentionOpen] = useState(false);
  const [mentionTarget, setMentionTarget] = useState<SeatAssignment | null>(null);
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const autoStarted = useRef(false);
  const anchorRef = useRef<{ scrollTop: number; scrollHeight: number; count: number } | null>(null);

  const viewer = useViewer();
  const quotaInsufficient = isQuotaInsufficient(viewer);
  const guest = viewer !== null && !viewer.authed ? viewer : null;
  const guestBar =
    guest === null ? null : <GuestBar text={guestChatBarText(guest.guestRemaining)} />;
  const profileRequired = viewer !== null && viewer.authed && !viewer.profileCompleted;
  const [profileOpen, setProfileOpen] = useState(false);
  const profileShown = useRef(false);
  const signIn = useSignIn();
  const login = () => {
    setGuestExhausted(false);
    void signIn();
  };

  // 首次进群聊先补资料；关掉浮层后不再自动弹，发送时仍会拦回浮层。
  useEffect(() => {
    if (profileRequired && !profileShown.current) {
      profileShown.current = true;
      setProfileOpen(true);
    }
  }, [profileRequired]);

  const active = state.phase !== 'idle';
  const streaming = state.phase === 'matching' || state.phase === 'streaming';
  const paused = state.phase === 'paused';
  const pendingStart =
    initialTopic !== undefined &&
    state.phase === 'idle' &&
    state.failure === null &&
    persisted.length === 0;
  const matching = state.phase === 'matching' || pendingStart;
  const seats = state.seats ?? persistedSeats;
  const failure = state.failure;
  const matchFailed = failure !== null && failure.code === 'match-empty';

  useEffect(() => {
    if (initialTopic === undefined || conversationId === undefined) return;
    if (profileRequired) return;
    // 余额不足一条时不自动开桌：输入位已经换成补额。
    if (quotaInsufficient) return;
    if (autoStarted.current || autoStartedConversations.has(conversationId)) return;
    if (!messages.isSuccess || persisted.length > 0) return;
    autoStarted.current = true;
    autoStartedConversations.add(conversationId);
    void send(initialTopic);
  }, [
    conversationId,
    initialTopic,
    messages.isSuccess,
    persisted.length,
    profileRequired,
    quotaInsufficient,
    send,
  ]);

  // 只在最新一条变化时落到底部；往顶部拼接更早消息不改变最后一条，因此不会把视线拽走。
  const lastPersistedID = persisted.at(-1)?.id ?? null;
  useEffect(() => {
    const element = scrollRef.current;
    if (element === null) return;
    if (typeof element.scrollTo === 'function') {
      element.scrollTo({ top: element.scrollHeight });
    }
  }, [lastPersistedID, state.turns, active]);

  const loadEarlier = () => {
    const element = scrollRef.current;
    if (messages.hasNextPage !== true || messages.isFetchingNextPage) return;
    if (element !== null) {
      anchorRef.current = {
        scrollTop: element.scrollTop,
        scrollHeight: element.scrollHeight,
        count: persisted.length,
      };
    }
    void messages.fetchNextPage();
  };

  const handleScroll = () => {
    const element = scrollRef.current;
    if (element === null || element.scrollTop > EARLIER_TRIGGER_PX) return;
    loadEarlier();
  };

  useLayoutEffect(() => {
    const anchor = anchorRef.current;
    const element = scrollRef.current;
    if (anchor === null || element === null || persisted.length === anchor.count) return;
    anchorRef.current = null;
    const grown = element.scrollHeight - anchor.scrollHeight;
    const top = anchor.scrollTop + (grown > 0 ? grown : 0);
    if (typeof element.scrollTo === 'function') {
      element.scrollTo({ top });
    } else {
      element.scrollTop = top;
    }
  }, [persisted.length]);

  const sageByID = useMemo(
    () => new Map((directory.data?.sages ?? []).map((sage) => [sage.id, sage])),
    [directory.data],
  );
  const firstTopic = persisted.find((message) => message.role === 'user')?.content;
  const topic = state.topic !== '' ? state.topic : (initialTopic ?? firstTopic);
  const sageName = (seat: SeatAssignment): string =>
    sageByID.get(seat.sageId)?.name ?? `第 ${String(seat.seat)} 位`;

  const submit = () => {
    if (streaming) return;
    if (profileRequired) {
      setProfileOpen(true);
      return;
    }
    if (quotaInsufficient) return;
    const text = draft.trim();
    if (text === '') {
      setHint(EMPTY_HINT);
      return;
    }
    setHint(null);
    setDraft('');
    // 暂停期间另起话题：服务端把暂停轮提前终止，这一句按新问题开轮。
    if (paused) {
      setMentionTarget(null);
      void send(text);
      return;
    }
    if (mentionTarget !== null) {
      const target = mentionTarget;
      setMentionTarget(null);
      void send(text, { trigger: 'mention', mentionSageId: target.sageId });
      return;
    }
    // 已经开过一轮：这一句接在当轮阵容上追问，不重选人。
    if (persisted.length > 0 && persistedSeats !== null) {
      void send(text, { trigger: 'followup' });
      return;
    }
    void send(text);
  };

  if (conversationId === undefined) {
    return <Navigate to="/group/new" replace />;
  }

  const showEmptyRedirect =
    !messages.isPending &&
    !messages.isError &&
    persisted.length === 0 &&
    !streaming &&
    failure === null &&
    initialTopic === undefined;

  if (showEmptyRedirect) {
    return <Navigate to="/group/new" replace />;
  }

  let body: ReactNode;
  if (messages.isPending) {
    body = <ThreadSkeleton banner={guestBar} />;
  } else if (messages.isError) {
    body = (
      <div className="scroll">
        {guestBar}
        <div className="ly-page">
          <Notice
            title="历史记录没取到"
            message="网络断了。点重试再取一次。"
            actionLabel="重试"
            onAction={() => {
              void messages.refetch();
            }}
          />
        </div>
      </div>
    );
  } else {
    body = (
      <div className="scroll" ref={scrollRef} onScroll={handleScroll}>
        {guestBar}
        {matching ? <MatchingRoster /> : null}
        {matching || seats === null ? null : <Roster seats={seats} live={streaming} />}
        <div className="ly-thread">
          {messages.hasNextPage === true ? (
            <div className="ly-thread__earlier">
              <button
                className="ly-btn ly-btn--ghost"
                type="button"
                disabled={messages.isFetchingNextPage}
                onClick={loadEarlier}
              >
                看更早的
              </button>
              {messages.isFetchingNextPage ? (
                <p className="ly-thread__earlier-hint" role="status">
                  正在取更早的消息
                </p>
              ) : null}
            </div>
          ) : null}
          {messages.isFetchNextPageError ? (
            <div className="ly-thread__earlier">
              <div className="ly-inline" role="alert">
                <p className="ly-inline__text">更早的消息没取到。点重试只重取这一页。</p>
                <div className="ly-inline__actions">
                  <button className="ly-btn ly-btn--ghost" type="button" onClick={loadEarlier}>
                    重试
                  </button>
                </div>
              </div>
            </div>
          ) : null}
          {topic === undefined || topic === '' ? null : (
            <div className="ly-thread__card">
              <h2>今天的问题</h2>
              <p>{topic}</p>
            </div>
          )}
          {matchFailed ? (
            <Notice
              title={MATCH_EMPTY_MESSAGE}
              message="换一句再开一场，或者点重试再选一次。"
              actionLabel="重试"
              onAction={retry}
            />
          ) : null}
          {failure !== null && !matchFailed ? (
            <Notice title="这一轮没接住" message={failure.message} />
          ) : null}
          {persisted
            // 余额不足停下时没轮到或没写出来的座位不留空行。
            .filter((message) => message.role === 'user' || message.content !== '')
            .map((message) => {
              if (message.role === 'user') {
                return <MineTurn key={message.id} content={message.content} />;
              }
              const seat = seats?.find((item) => item.sageId === message.sageId)?.seat ?? 0;
              return (
                <GroupTurnView
                  key={message.id}
                  sage={message.sageId === null ? undefined : sageByID.get(message.sageId)}
                  seat={seat}
                  content={message.content}
                  status={message.status}
                />
              );
            })}
          {active
            ? state.turns.map((turn: GroupTurn) => (
                <GroupTurnView
                  key={turn.seat}
                  sage={sageByID.get(turn.sageId)}
                  seat={turn.seat}
                  content={turn.text}
                  status={turn.status}
                  inline={
                    paused && turn.messageId === state.pausedMessageId ? (
                      <CutInline
                        onRetry={() => {
                          void retrySeat();
                        }}
                        onNext={() => {
                          void nextSeat();
                        }}
                      />
                    ) : undefined
                  }
                />
              ))
            : null}
        </div>
      </div>
    );
  }

  const canCompose = failure === null && !matching && seats !== null && seats.length > 0;
  const canMention = seats !== null && seats.length > 0;

  // 余额不足一条时输入位转虚线，主行动变补额。
  const composer = quotaInsufficient ? (
    <QuotaComposer
      onTopUp={() => {
        setTopUpOpen(true);
      }}
    />
  ) : (
    <div className="ly-composer">
      {mentionTarget === null ? null : (
        <div className="ly-composer__at">
          <button
            className="ly-chip"
            type="button"
            aria-label={`取消点名 ${sageName(mentionTarget)}`}
            onClick={() => {
              setMentionTarget(null);
            }}
          >
            <span>@{sageName(mentionTarget)}</span>
            <span aria-hidden="true"> ×</span>
          </button>
        </div>
      )}
      <div className="ly-composer__row">
        <textarea
          className="ly-composer__field"
          id="ly-input"
          rows={1}
          maxLength={MAX_INPUT}
          placeholder={COMPOSER_PLACEHOLDER}
          aria-label={COMPOSER_LABEL}
          value={draft}
          onChange={(event) => {
            setHint(null);
            setDraft(event.target.value);
          }}
        />
        {streaming ? (
          <button
            className="ly-iconbtn ly-iconbtn--stop"
            type="button"
            aria-label="停止"
            onClick={stop}
          >
            <StopIcon />
          </button>
        ) : (
          <>
            {canMention ? (
              <button
                className="ly-iconbtn"
                type="button"
                aria-label={MENTION_TITLE}
                onClick={() => {
                  setMentionOpen(true);
                }}
              >
                <AtIcon />
              </button>
            ) : null}
            <button
              className="ly-iconbtn ly-iconbtn--send"
              type="button"
              aria-label="发送"
              onClick={submit}
            >
              <SendIcon />
            </button>
          </>
        )}
      </div>
      {hint === null ? null : (
        <p className="ly-composer__hint" role="alert">
          {hint}
        </p>
      )}
    </div>
  );

  return (
    <div className="app">
      <ConversationAppBar title="圆桌" />
      {body}
      {canCompose ? composer : null}
      {guestExhausted ? <GuestExhaustedDialog onLogin={login} /> : null}
      {quotaExhausted ? (
        <QuotaDialog
          kind="group"
          onTopUp={() => {
            setQuotaExhausted(false);
            setTopUpOpen(true);
          }}
          onClose={() => {
            setQuotaExhausted(false);
          }}
        />
      ) : null}
      {mentionOpen && seats !== null ? (
        <MentionSheet
          seats={seats}
          sages={sageByID}
          onPick={(seat) => {
            setMentionTarget(seat);
            setMentionOpen(false);
          }}
          onClose={() => {
            setMentionOpen(false);
          }}
        />
      ) : null}
      {topUpOpen ? (
        <TopUpDrawer
          onClose={() => {
            setTopUpOpen(false);
          }}
        />
      ) : null}
      {profileOpen ? (
        <ProfileDialog
          onClose={() => {
            setProfileOpen(false);
          }}
        />
      ) : null}
    </div>
  );
}
