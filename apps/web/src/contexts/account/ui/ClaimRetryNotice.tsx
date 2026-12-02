import { useClaimRetry } from './accountProvider';

// 登录成功但游客会话没认领上时的提示：一次重试，不挡住页面其他操作。
export function ClaimRetryNotice() {
  const claimRetry = useClaimRetry();
  if (claimRetry === null) return null;
  return (
    <div className="ly-guestbar ly-claimbar" role="status">
      <span className="ly-guestbar__text">游客期间的对话没认领上。</span>
      <button
        className="ly-link"
        type="button"
        onClick={() => {
          void claimRetry.retry();
        }}
      >
        重试
      </button>
      <button className="ly-link" type="button" onClick={claimRetry.dismiss}>
        不用了
      </button>
    </div>
  );
}
