import { Link } from 'react-router';

export function NotFoundPage() {
  return (
    <div className="app">
      <div className="scroll">
        <div className="ly-page">
          <h1 className="ly-section__title">没有这一页</h1>
          <Link className="ly-btn ly-btn--ghost" to="/">
            回首页
          </Link>
        </div>
      </div>
    </div>
  );
}
