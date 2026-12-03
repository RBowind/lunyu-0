import { useState } from 'react';
import {
  AVATAR_MARKS,
  NICK_MAX_LENGTH,
  checkNick,
  countNick,
  normalizeNick,
  type AvatarMark,
} from '../domain/profile';
import { useSaveProfile } from './accountProvider';

const NICK_HINT = '昵称要填 1 到 12 字';
const EMPTY_HINT = '先写一个昵称';
const MARK_HINT = '选一个标记';
const SAVE_FAILED = '资料没保存成功，再试一次';

export function ProfileDialog({ onClose }: { onClose: () => void }) {
  const saveProfile = useSaveProfile();
  const [nick, setNick] = useState('');
  const [mark, setMark] = useState<AvatarMark | null>(null);
  const [hint, setHint] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const problem = checkNick(nick);
  const valid = problem === null && mark !== null;

  const submit = async () => {
    if (saving) return;
    if (problem === 'empty') {
      setHint(EMPTY_HINT);
      return;
    }
    if (problem === 'too-long') {
      setHint(NICK_HINT);
      return;
    }
    if (mark === null) {
      setHint(MARK_HINT);
      return;
    }
    setSaving(true);
    setHint(null);
    try {
      await saveProfile({ nick: normalizeNick(nick), avatarMark: mark });
      onClose();
    } catch {
      setHint(SAVE_FAILED);
    } finally {
      setSaving(false);
    }
  };

  return (
    <dialog className="od-dialog od-dialog--modal" open aria-label="补全资料">
      <div className="backdrop" />
      <div className="modal-card">
        <h2 className="ly-modal__title">补全资料</h2>
        <p className="ly-modal__text">写上昵称、选一个标记，之后在这张桌上署名。</p>
        <div className="ly-profile">
          <label className="ly-profile__label" htmlFor="ly-profile-nick">
            昵称
          </label>
          <input
            id="ly-profile-nick"
            className="ly-profile__field"
            type="text"
            value={nick}
            maxLength={NICK_MAX_LENGTH}
            placeholder="12 字以内"
            onChange={(event) => {
              setNick(event.target.value);
              setHint(null);
            }}
          />
          <p className="ly-profile__counter">
            {countNick(nick)}/{NICK_MAX_LENGTH}
          </p>
          <p className="ly-profile__label" id="ly-profile-marks-label">
            头像标记
          </p>
          <div
            className="ly-profile__marks"
            role="radiogroup"
            aria-labelledby="ly-profile-marks-label"
          >
            {AVATAR_MARKS.map((value) => (
              <button
                key={value}
                className="ly-profile__mark"
                type="button"
                role="radio"
                aria-checked={value === mark}
                onClick={() => {
                  setMark(value);
                  setHint(null);
                }}
              >
                {value}
              </button>
            ))}
          </div>
        </div>
        {hint === null ? null : (
          <p className="ly-profile__hint" role="alert">
            {hint}
          </p>
        )}
        <div className="ly-modal__actions">
          <button
            className="ly-btn ly-btn--primary"
            type="button"
            disabled={!valid || saving}
            onClick={() => {
              void submit();
            }}
          >
            完成
          </button>
          <button className="ly-btn ly-btn--quiet" type="button" onClick={onClose}>
            稍后再说
          </button>
        </div>
      </div>
    </dialog>
  );
}
