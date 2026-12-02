// 游客次数用尽：私聊与群聊共用同一个单键窗，主行动只有「去登录」。
export function GuestExhaustedDialog({ onLogin }: { onLogin: () => void }) {
  return (
    <dialog className="od-dialog od-dialog--modal" open aria-labelledby="guest-exhausted-title">
      <div className="backdrop" />
      <div className="modal-card">
        <h2 className="ly-modal__title" id="guest-exhausted-title">
          免费体验用完了
        </h2>
        <p className="ly-modal__text">登录后可以接着聊，这些对话留在账号里。</p>
        <div className="ly-modal__actions">
          <button className="ly-btn ly-btn--primary" type="button" onClick={onLogin}>
            去登录
          </button>
        </div>
      </div>
    </dialog>
  );
}
