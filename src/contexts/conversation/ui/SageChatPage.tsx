import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { Link, useParams } from 'react-router';
import {
  BalanceBadge,
  GuestBar,
  ProfileDialog,
  useRefreshViewer,
  useSignIn,
  useViewer,
} from '../../account/ui';
import {
  guestChatBarText,
  guestComposerText,
  isQuotaInsufficient,
} from '../../account/domain/viewer';
import { useSageDirectory } from '../../catalog/ui/useSageDirectory';
import { resolvePortrait } from '../../catalog/ui/portraitAssets';
import type { Sage } from '../../catalog/domain/sage';
import type { Message } from '../domain/message';
import { ConversationError, mergeMessagePages } from '../app/conversation';
import { useConversationMessages, useOpenConversation } from './useConversation';
import { QuotaComposer, QuotaDialog } from './QuotaDialog';
import { TopUpDrawer } from '../../wallet/ui';
import { GuestExhaustedDialog } from './GuestExhaustedDialog';
import { rememberConversation } from './lastConversation';
import { useRoundStream } from './useRoundStream';

const EMPTY_HINT = '先写一句再发送';
const PLACEHOLDER = '说点什么';
// 离顶部这么近就当作要往上翻，同时留出“看更早的”按钮给键盘与读屏。
const EARLIER_TRIGGER_PX = 80;

function BackIcon() {
  return (
    <svg className="od-icon" viewBox="0 0 20 20" aria-hidden="true" focusable="false">
      <path d="M12.5 4.5 7 10l5.5 5.5" />
    </svg>
  );
}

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

function ChatAppBar({ title }: { title: string }) {
  const viewer = useViewer();
  return (
    <header className="ly-appbar">
      <Link className="ly-appbar__back" to="/" aria-label="返回">
        <BackIcon />
      </Link>
      <h2 className="ly-appbar__title">{title}</h2>
      <span className="ly-appbar__slot">
        <BalanceBadge viewer={viewer} />
      </span>
    </header>
  );
}

function ThreadSkeleton() {
  return (
    <div className="ly-thread" aria-busy="true">
      <p className="ly-notice__text" style={{ margin: '0 0 8px' }}>
        历史记录在加载
      </p>
      {[0, 1, 2].map((index) => (
        <div className="ly-turn" key={index}>
          <div className="ly-turn__head">
            <span className="ly-skeleton ly-skeleton--circle" style={{ width: 30, height: 30 }} />
            <span className="ly-skeleton ly-skeleton--line" style={{ width: 88 }} />
          </div>
          <div
            className="ly-skeleton ly-skeleton--line"
            style={{ margin: '12px 0 0 42px', width: '82%' }}
          />
          <div
            className="ly-skeleton ly-skeleton--line"
            style={{ margin: '8px 0 0 42px', width: '64%' }}
          />
        </div>
      ))}
    </div>
  );
}

function SageTurn({
  sage,
  content,
  status,
  inline,
}: {
  sage: Sage;
  content: string;
  status: Message['status'];
  inline?: ReactNode;
}) {
  const portrait = resolvePortrait(sage.portraitUrl);
  return (
    <article
      className={`ly-turn${status === 'cut' ? ' is-cut' : ''}${status === 'speaking' ? ' is-speaking' : ''}`}
    >
      <div className="ly-turn__head">
        {portrait === undefined ? (
          <span className="ly-turn__portrait" aria-hidden="true" />
        ) : (
          <img className="ly-turn__portrait" src={portrait} alt="" width={30} height={30} />
        )}
        <span className="ly-turn__name">{sage.name}</span>
        <span className="ly-turn__life">{sage.lifeLabel}</span>
      </div>
      <div className="ly-turn__body">{content}</div>
      {inline}
    </article>
  );
}

const CUT_INLINE_TEXT = '已经写出来的部分都保留着。重试会从断的地方接着答。';
// 轮建好了但一个座位的正文都没出来：没有可续写的东西，只能结束这一轮。
const NO_CONTENT_FAILURE = '这一轮没有写出正文。';

// 没写出任何正文时没有可续写的对象，只留「就这样吧」结束这一轮。
function CutInline({
  text = CUT_INLINE_TEXT,
  onRetry,
  onAccept,
}: {
  text?: string;
  onRetry: (() => void) | null;
  onAccept: () => void;
}) {
  return (
    <div className="ly-inline" role="alert">
      <p className="ly-inline__text">{text}</p>
      <div className="ly-inline__actions">
        {onRetry === null ? null : (
          <button className="ly-btn ly-btn--ghost" type="button" onClick={onRetry}>
            重试
          </button>
        )}
        <button className="ly-btn ly-btn--quiet" type="button" onClick={onAccept}>
          就这样吧
        </button>
      </div>
    </div>
  );
}

function MineTurn({ content }: { content: string }) {
  return (
    <div className="ly-mine">
      <div className="ly-mine__bubble">{content}</div>
    </div>
  );
}

function Cover({ sage, onQuestion }: { sage: Sage; onQuestion: (question: string) => void }) {
  const portrait = resolvePortrait(sage.portraitUrl);
  return (
    <section className="ly-cover">
      {portrait === undefined ? (
        <span className="ly-cover__portrait" aria-hidden="true" />
      ) : (
        <img
          className="ly-cover__portrait"
          src={portrait}
          alt={sage.name}
          width={76}
          height={76}
          loading="eager"
        />
      )}
      <h2 className="ly-cover__name">{sage.name}</h2>
      <p className="ly-cover__title">{sage.title}</p>
      <p className="ly-cover__life">{sage.lifeLabel}</p>
      <p className="ly-cover__welcome">{sage.welcome}</p>
      <div className="ly-questions">
        {sage.questions.map((question) => (
          <button
            className="ly-question"
            key={question}
            type="button"
            onClick={() => {
              onQuestion(question);
            }}
          >
            {question}
          </button>
        ))}
      </div>
    </section>
  );
}

function Notice({
  title,
  message,
  actionLabel,
  onAction,
  banner,
}: {
  title: string;
  message: string;
  actionLabel?: string;
  onAction?: () => void;
  banner?: ReactNode;
}) {
  return (
    <div className="scroll">
      {banner}
      <div className="ly-page">
        <div className="ly-notice" role="alert">
          <h3 className="ly-notice__title">{title}</h3>
          <p className="ly-notice__text">{message}</p>
          <div className="ly-notice__actions">
            {actionLabel !== undefined && onAction !== undefined ? (
              <button className="ly-btn ly-btn--ghost" type="button" onClick={onAction}>
                {actionLabel}
              </button>
            ) : null}
            <Link className="ly-btn ly-btn--ghost" to="/">
              回首页
            </Link>
          </div>
        </div>
      </div>
    </div>
  );
}

function errorCodeOf(error: unknown): string | null {
  return error instanceof ConversationError ? error.code : null;
}

// 登录动作归议题 14；这里只留出口，不自己造登录页。
export function SageChatPage({ onLogin }: { readonly onLogin?: () => void }) {
  const params = useParams();
  const sageId = Number(params.id);
  const validID = Number.isInteger(sageId) && sageId > 0;
  const directory = useSageDirectory();
  const sage = directory.data?.sages.find((item) => item.id === sageId);
  const conversation = useOpenConversation(validID ? sageId : 0, validID && sage !== undefined);
  const conversationId = conversation.data?.conversationId;
  const messages = useConversationMessages(conversationId);

  // 首页错误态靠这条记录回上次的私聊；只记最近一次，不攒历史。
  useEffect(() => {
    if (conversationId === undefined) return;
    rememberConversation({ kind: 'single', conversationId, sageId });
  }, [conversationId, sageId]);

  const refreshLatest = messages.refreshLatest;
  const refreshViewer = useRefreshViewer();
  // 按条计费的扣减攒到轮末才取一次，流式过程中余额不动。
  const onSettled = useCallback(async () => {
    await Promise.all([refreshLatest(), refreshViewer()]);
  }, [refreshLatest, refreshViewer]);

  const [guestExhausted, setGuestExhausted] = useState(false);
  const onGuestExhausted = useCallback(() => {
    setGuestExhausted(true);
  }, []);
  const [quotaExhausted, setQuotaExhausted] = useState(false);
  const [topUpOpen, setTopUpOpen] = useState(false);
  const onQuotaExhausted = useCallback(() => {
    setQuotaExhausted(true);
  }, []);
  const { state, send, stop, retry, accept } = useRoundStream({
    conversationId,
    onSettled,
    onGuestExhausted,
    onQuotaExhausted,
  });
  const viewer = useViewer();
  const quotaInsufficient = isQuotaInsufficient(viewer);
  const guest = viewer !== null && !viewer.authed ? viewer : null;
  const guestBar =
    guest === null ? null : <GuestBar text={guestChatBarText(guest.guestRemaining)} />;
  const composerText = guest === null ? PLACEHOLDER : guestComposerText(guest.guestRemaining);
  const profileRequired = viewer !== null && viewer.authed && !viewer.profileCompleted;
  const [draft, setDraft] = useState('');
  const [hint, setHint] = useState<string | null>(null);
  const [profileOpen, setProfileOpen] = useState(false);
  const profileShown = useRef(false);
  const scrollRef = useRef<HTMLDivElement | null>(null);

  // 首次进入对话前弹一次；关掉后不再自动弹，发送时仍会拦回浮层。
  useEffect(() => {
    if (profileRequired && !profileShown.current) {
      profileShown.current = true;
      setProfileOpen(true);
    }
  }, [profileRequired]);

  const pages = messages.data?.pages;
  const merged = useMemo(() => mergeMessagePages(pages ?? []), [pages]);
  const persisted = merged.filter(
    (message) =>
      state.status === 'idle' ||
      (message.id !== state.messageId && message.id !== state.userMessageId),
  );
  const lastPersistedId = persisted.at(-1)?.id ?? null;
  const streaming = state.status === 'streaming';
  const paused = state.status === 'paused';
  const active = state.status !== 'idle';

  const anchorRef = useRef<{ scrollTop: number; scrollHeight: number; count: number } | null>(null);

  // 只在最新一条变化时落到底部；往顶部拼接更早消息不改变最后一条，因此不会把视线拽走。
  useEffect(() => {
    const element = scrollRef.current;
    if (element === null) return;
    if (typeof element.scrollTo === 'function') {
      element.scrollTo({ top: element.scrollHeight });
    }
  }, [lastPersistedId, state.replyText, streaming, paused]);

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

  const submit = (forced?: string) => {
    if (streaming) return;
    if (profileRequired) {
      setProfileOpen(true);
      return;
    }
    // 余额不足一条时不发请求：输入位已经换成补额。
    if (quotaInsufficient) return;
    const candidate = forced ?? draft;
    if (candidate.trim() === '') {
      setHint(EMPTY_HINT);
      return;
    }
    setHint(null);
    setDraft('');
    void send(candidate);
  };

  const signIn = useSignIn();
  const login = () => {
    setGuestExhausted(false);
    if (onLogin !== undefined) {
      onLogin();
      return;
    }
    void signIn();
  };

  const reload = () => {
    if (conversation.isError) {
      void conversation.refetch();
      return;
    }
    void messages.refetch();
  };

  const directoryProblem = directory.isError ? (
    <Notice
      title="智者名单没取到"
      message="网络断了。点重试再取一次。"
      actionLabel="重试"
      onAction={reload}
      banner={guestBar}
    />
  ) : null;

  const unavailable = (
    <Notice title="这位智者暂时不在" message="回首页看看其他智者。" banner={guestBar} />
  );

  const notFound = !validID || (directory.isSuccess && sage === undefined);

  const conversationError = conversation.isError ? errorCodeOf(conversation.error) : null;
  const offline = conversationError === 'sage-offline' || conversationError === 'not-found';

  const historyLoading =
    directory.isPending ||
    (sage !== undefined &&
      (conversation.isPending || (conversationId !== undefined && messages.isPending)));

  let body = null;
  if (notFound || offline) {
    body = unavailable;
  } else if (directoryProblem !== null) {
    body = directoryProblem;
  } else if (conversation.isError) {
    body = (
      <Notice
        title="会话没取到"
        message="网络断了。点重试再取一次。"
        actionLabel="重试"
        onAction={reload}
        banner={guestBar}
      />
    );
  } else if (historyLoading) {
    body = (
      <div className="scroll" ref={scrollRef}>
        {guestBar}
        <ThreadSkeleton />
      </div>
    );
  } else if (messages.isError && persisted.length === 0) {
    // 与断流同一套行内说明：正文区还在原处，只把取历史这件事说清楚，并且重试只重取历史。
    body = (
      <div className="scroll" ref={scrollRef}>
        {guestBar}
        <div className="ly-thread">
          <article className="ly-turn is-cut">
            <div className="ly-inline" role="alert">
              <p className="ly-inline__text">历史记录没取到。重试只重新取历史，不会新开对话。</p>
              <div className="ly-inline__actions">
                <button className="ly-btn ly-btn--ghost" type="button" onClick={reload}>
                  重试
                </button>
              </div>
            </div>
          </article>
        </div>
      </div>
    );
  } else if (sage !== undefined) {
    const empty = persisted.length === 0 && !active;
    body = (
      <div className="scroll" ref={scrollRef} onScroll={handleScroll}>
        {guestBar}
        {empty ? (
          <Cover
            sage={sage}
            onQuestion={(question) => {
              submit(question);
            }}
          />
        ) : (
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
            {persisted
              // 余额不足停下时没写出来的座位不留空行。
              .filter((message) => message.role === 'user' || message.content !== '')
              .map((message) => {
                if (message.role === 'user') {
                  return <MineTurn key={message.id} content={message.content} />;
                }
                const speaker =
                  directory.data?.sages.find((item) => item.id === message.sageId) ?? sage;
                return (
                  <SageTurn
                    key={message.id}
                    sage={speaker}
                    content={message.content}
                    status={message.status}
                  />
                );
              })}
            {active ? (
              <>
                <MineTurn content={state.userText} />
                {paused && state.messageId === null ? (
                  // 轮已建、一个座位的正文都没出来：不留空应答，只说明失败并给结束出口。
                  <article className="ly-turn is-cut">
                    <CutInline
                      text={NO_CONTENT_FAILURE}
                      onRetry={null}
                      onAccept={() => {
                        void accept();
                      }}
                    />
                  </article>
                ) : (
                  <SageTurn
                    sage={sage}
                    content={state.replyText}
                    status={state.replyStatus}
                    inline={
                      paused ? (
                        <CutInline
                          onRetry={
                            state.messageId === null
                              ? null
                              : () => {
                                  void retry();
                                }
                          }
                          onAccept={() => {
                            void accept();
                          }}
                        />
                      ) : undefined
                    }
                  />
                )}
              </>
            ) : null}
          </div>
        )}
      </div>
    );
  }

  // 余额不足一条时输入位转虚线，主行动变补额。
  const composer = quotaInsufficient ? (
    <QuotaComposer
      onTopUp={() => {
        setTopUpOpen(true);
      }}
    />
  ) : (
    <div className="ly-composer">
      <div className="ly-composer__row">
        <textarea
          className="ly-composer__field"
          id="ly-input"
          rows={1}
          maxLength={1000}
          placeholder={composerText}
          aria-label={composerText}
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
          <button
            className="ly-iconbtn ly-iconbtn--send"
            type="button"
            aria-label={composerText}
            onClick={() => {
              submit();
            }}
          >
            <SendIcon />
          </button>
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
      <ChatAppBar title={sage?.name ?? '私聊'} />
      {body}
      {notFound || offline || directory.isError || conversation.isError ? null : composer}
      {guestExhausted ? <GuestExhaustedDialog onLogin={login} /> : null}
      {quotaExhausted ? (
        <QuotaDialog
          kind="single"
          onTopUp={() => {
            setQuotaExhausted(false);
            setTopUpOpen(true);
          }}
          onClose={() => {
            setQuotaExhausted(false);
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
