import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { ProfileDialog, useViewer } from '../../account/ui';
import { isAbortError } from '../app/conversation';
import { ConversationAppBar } from './ConversationAppBar';
import { useConversationPort } from './conversationProvider';

const MAX_TOPIC = 1000;
const EMPTY_HINT = '先写一句你想聊的话题';
const OPEN_FAILED_HINT = '圆桌没开成，再点一次试试';
const SAMPLES = [
  '一个人怎样才算真的把一件事想清楚了？',
  '判断力是练出来的，还是天生就有的？',
];

export function ComposePage() {
  const port = useConversationPort();
  const navigate = useNavigate();
  const [draft, setDraft] = useState('');
  const [hint, setHint] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const count = Array.from(draft).length;

  const viewer = useViewer();
  const profileRequired = viewer !== null && viewer.authed && !viewer.profileCompleted;
  const [profileOpen, setProfileOpen] = useState(false);
  const profileShown = useRef(false);

  // 首次开桌先补资料；关掉浮层后不再自动弹，点「开一场」仍会拦回浮层。
  useEffect(() => {
    if (profileRequired && !profileShown.current) {
      profileShown.current = true;
      setProfileOpen(true);
    }
  }, [profileRequired]);

  const submit = async () => {
    if (submitting) return;
    if (profileRequired) {
      setProfileOpen(true);
      return;
    }
    const topic = draft.trim();
    if (topic === '') {
      setHint(EMPTY_HINT);
      return;
    }
    setHint(null);
    setSubmitting(true);
    try {
      const summary = await port.openGroup(new AbortController().signal);
      void navigate(`/group/${summary.conversationId}`, { state: { topic } });
    } catch (error) {
      if (isAbortError(error)) return;
      setHint(OPEN_FAILED_HINT);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="app">
      <ConversationAppBar title="开一场圆桌" />
      <div className="scroll">
        <div className="ly-topic">
          <textarea
            className="ly-topic__field"
            id="ly-topic-input"
            maxLength={MAX_TOPIC}
            placeholder="先写一句你想聊的话题"
            aria-label="先写一句你想聊的话题"
            value={draft}
            onChange={(event) => {
              setHint(null);
              setDraft(event.target.value);
            }}
          />
          <p className="ly-topic__counter">
            {count} / {MAX_TOPIC}
          </p>
          {hint === null ? (
            <p className="ly-topic__hint" />
          ) : (
            <p className="ly-topic__hint" role="alert">
              {hint}
            </p>
          )}
          <section className="ly-topic__samples">
            <p className="ly-topic__label">别人这样问</p>
            {SAMPLES.map((sample) => (
              <button
                className="ly-chip"
                key={sample}
                type="button"
                onClick={() => {
                  setHint(null);
                  setDraft(sample);
                }}
              >
                {sample}
              </button>
            ))}
          </section>
          <section className="ly-topic__note">
            <h3>开一场之后</h3>
            <p>圆桌按智者发言计费，轮末一次结清。中途停下，已经写出来的部分照旧保留。</p>
          </section>
          <button
            className="ly-btn ly-btn--primary ly-btn--block ly-topic__submit"
            type="button"
            disabled={submitting}
            onClick={() => {
              void submit();
            }}
          >
            开一场
          </button>
        </div>
      </div>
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
