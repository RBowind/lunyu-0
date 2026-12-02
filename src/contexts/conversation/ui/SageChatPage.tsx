import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { Link, useParams } from 'react-router';
import { BalanceBadge, useViewer } from '../../account/ui';
import { useSageDirectory } from '../../catalog/ui/useSageDirectory';
import { resolvePortrait } from '../../catalog/ui/portraitAssets';
import type { Sage } from '../../catalog/domain/sage';
import type { Message } from '../domain/message';
import { ConversationError } from '../app/conversation';
import { useConversationMessages, useOpenConversation } from './useConversation';
import { useRoundStream } from './useRoundStream';

const EMPTY_HINT = '先写一句再发送';
const PLACEHOLDER = '说点什么';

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

function CutInline({ onRetry, onAccept }: { onRetry: () => void; onAccept: () => void }) {
  return (
    <div className="ly-inline">
      <p className="ly-inline__text">{CUT_INLINE_TEXT}</p>
      <div className="ly-inline__actions">
        <button className="ly-btn ly-btn--ghost" type="button" onClick={onRetry}>
          重试
        </button>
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
}: {
  title: string;
  message: string;
  actionLabel?: string;
  onAction?: () => void;
}) {
  return (
    <div className="scroll">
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

export function SageChatPage() {
  const params = useParams();
  const sageId = Number(params.id);
  const validID = Number.isInteger(sageId) && sageId > 0;
  const directory = useSageDirectory();
  const sage = directory.data?.sages.find((item) => item.id === sageId);
  const conversation = useOpenConversation(validID ? sageId : 0, validID && sage !== undefined);
  const conversationId = conversation.data?.conversationId;
  const messages = useConversationMessages(conversationId);

  const refetchMessages = messages.refetch;
  const onSettled = useCallback(async () => {
    await refetchMessages();
  }, [refetchMessages]);

  const { state, send, stop, retry, accept } = useRoundStream({ conversationId, onSettled });
  const [draft, setDraft] = useState('');
  const [hint, setHint] = useState<string | null>(null);
  const scrollRef = useRef<HTMLDivElement | null>(null);

  const persisted = (messages.data?.items ?? []).filter(
    (message) =>
      state.status === 'idle' ||
      (message.id !== state.messageId && message.id !== state.userMessageId),
  );
  const streaming = state.status === 'streaming';
  const paused = state.status === 'paused';
  const active = state.status !== 'idle';

  useEffect(() => {
    const element = scrollRef.current;
    if (element === null) return;
    if (typeof element.scrollTo === 'function') {
      element.scrollTo({ top: element.scrollHeight });
    }
  }, [persisted.length, state.replyText, streaming, paused]);

  const submit = (forced?: string) => {
    if (streaming) return;
    const candidate = forced ?? draft;
    if (candidate.trim() === '') {
      setHint(EMPTY_HINT);
      return;
    }
    setHint(null);
    setDraft('');
    void send(candidate);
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
    />
  ) : null;

  const unavailable = <Notice title="这位智者暂时不在" message="回首页看看其他智者。" />;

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
      />
    );
  } else if (historyLoading) {
    body = (
      <div className="scroll" ref={scrollRef}>
        <ThreadSkeleton />
      </div>
    );
  } else if (messages.isError) {
    body = (
      <Notice
        title="历史记录没取到"
        message="网络断了。点重试再取一次。"
        actionLabel="重试"
        onAction={reload}
      />
    );
  } else if (sage !== undefined) {
    const empty = persisted.length === 0 && !active;
    body = (
      <div className="scroll" ref={scrollRef}>
        {empty ? (
          <Cover
            sage={sage}
            onQuestion={(question) => {
              submit(question);
            }}
          />
        ) : (
          <div className="ly-thread">
            {persisted.map((message) => {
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
                <SageTurn
                  sage={sage}
                  content={state.replyText}
                  status={state.replyStatus}
                  inline={
                    paused ? (
                      <CutInline
                        onRetry={() => {
                          void retry();
                        }}
                        onAccept={() => {
                          void accept();
                        }}
                      />
                    ) : undefined
                  }
                />
              </>
            ) : null}
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="app">
      <ChatAppBar title={sage?.name ?? '私聊'} />
      {body}
      {notFound || offline || directory.isError || conversation.isError ? null : (
        <div className="ly-composer">
          <div className="ly-composer__row">
            <textarea
              className="ly-composer__field"
              id="ly-input"
              rows={1}
              maxLength={1000}
              placeholder={PLACEHOLDER}
              aria-label="发送"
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
                aria-label="发送"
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
      )}
    </div>
  );
}