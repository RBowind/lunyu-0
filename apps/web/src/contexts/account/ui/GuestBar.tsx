import { useSignIn } from './accountProvider';

// 游客提醒条：剩余次数与登录入口。三屏共用同一套样式，只换文案。
export function GuestBar({ text }: { readonly text: string }) {
  const signIn = useSignIn();
  return (
    <div className="ly-guestbar">
      <span className="ly-guestbar__text">{text}</span>
      {/* 登录静默完成，成功后原地刷新账户状态，不跳页。 */}
      <button
        className="ly-link"
        type="button"
        onClick={() => {
          void signIn();
        }}
      >
        登录
      </button>
    </div>
  );
}
