const QUOTA_TITLE = '鱼元余额不足';
const SINGLE_TEXT = '这一轮已经停下，上面写出来的内容不会丢。用邀请码或兑换码补额后可以接着聊。';
const GROUP_TEXT = '这轮到此为止，上面两位说过的话都留着。补额后可以开新的圆桌，或把这局接着开完。';
const COMPOSER_NOTE = '鱼元用完了，补额后可以继续';

// 「去补额」打开补额抽屉，「我知道了」只收起说明。
export function QuotaDialog({
  kind,
  onTopUp,
  onClose,
}: {
  readonly kind: 'single' | 'group';
  readonly onTopUp: () => void;
  readonly onClose: () => void;
}) {
  return (
    <dialog className="od-dialog od-dialog--modal" open aria-labelledby="quota-title">
      <div className="backdrop" />
      <div className="modal-card">
        <h2 className="ly-modal__title" id="quota-title">
          {QUOTA_TITLE}
        </h2>
        <p className="ly-modal__text">{kind === 'single' ? SINGLE_TEXT : GROUP_TEXT}</p>
        <div className="ly-modal__actions">
          <button className="ly-btn ly-btn--primary" type="button" onClick={onTopUp}>
            去补额
          </button>
          <button className="ly-btn ly-btn--quiet" type="button" onClick={onClose}>
            我知道了
          </button>
        </div>
      </div>
    </dialog>
  );
}

// 鱼元不足一条：输入位转虚线，主行动变补额。
export function QuotaComposer({ onTopUp }: { readonly onTopUp?: () => void }) {
  return (
    <div className="ly-composer is-dashed">
      <div className="ly-composer__row">
        <p className="ly-composer__note">{COMPOSER_NOTE}</p>
        <button className="ly-btn ly-btn--primary" type="button" onClick={onTopUp}>
          补额
        </button>
      </div>
    </div>
  );
}
