import { useState, type FormEvent } from 'react';
import { formatFish } from '../../account/domain/balance';
import { topUpErrorMessage, type TopUpResult } from '../app/topup';
import { useRedeemCode } from './walletProvider';

const TITLE = '补额';
const TEXT = '补额走邀请码或兑换码，不设充值。一个码只能用一次。';
const PLACEHOLDER = '兑换码';
const EMPTY_HINT = '先填一个兑换码';
const SUBMIT_LABEL = '兑换';
const BUSY_LABEL = '兑换中';
const CANCEL_LABEL = '取消';
const DONE_LABEL = '完成';

function successText(result: TopUpResult): string {
  return `补额成功，入账 ${formatFish(result.amountFish)} 鱼元，当前余额 ${formatFish(result.balanceFish)} 鱼元。`;
}

export function TopUpDrawer({ onClose }: { readonly onClose: () => void }) {
  const redeem = useRedeemCode();
  const [raw, setRaw] = useState('');
  const [hint, setHint] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<TopUpResult | null>(null);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || done !== null) return;
    const code = raw.trim();
    if (code === '') {
      setHint(EMPTY_HINT);
      return;
    }
    setBusy(true);
    setHint(null);
    try {
      setDone(await redeem(code));
    } catch (error) {
      setHint(topUpErrorMessage(error));
    } finally {
      setBusy(false);
    }
  };

  return (
    <dialog className="od-dialog od-dialog--sheet" open aria-labelledby="topup-title">
      <div className="backdrop" />
      <form
        className="sheet"
        onSubmit={(event) => {
          void submit(event);
        }}
      >
        <span className="sheet-handle" />
        <h3 className="sheet-title" id="topup-title">
          {TITLE}
        </h3>
        {done === null ? (
          <>
            <p className="ly-sheet__text">{TEXT}</p>
            <input
              className="ly-sheet__field"
              type="text"
              value={raw}
              placeholder={PLACEHOLDER}
              aria-label={PLACEHOLDER}
              autoComplete="off"
              autoCapitalize="characters"
              onChange={(event) => {
                setRaw(event.target.value);
                setHint(null);
              }}
            />
            {hint === null ? null : (
              <p className="ly-sheet__text" role="alert">
                {hint}
              </p>
            )}
            <div className="ly-sheet__actions">
              <button className="ly-btn ly-btn--quiet" type="button" onClick={onClose}>
                {CANCEL_LABEL}
              </button>
              <button className="ly-btn ly-btn--primary" type="submit" disabled={busy}>
                {busy ? BUSY_LABEL : SUBMIT_LABEL}
              </button>
            </div>
          </>
        ) : (
          <>
            <p className="ly-sheet__text">{successText(done)}</p>
            <div className="ly-sheet__actions">
              <button className="ly-btn ly-btn--primary" type="button" onClick={onClose}>
                {DONE_LABEL}
              </button>
            </div>
          </>
        )}
      </form>
    </dialog>
  );
}
