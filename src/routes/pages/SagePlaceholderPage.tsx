import logoUrl from '../../../design/source/assets/lunyu-logo.png';
import { Link, useParams } from 'react-router';
import { AppBar } from '../../ui';

export function SagePlaceholderPage() {
  const params = useParams();
  const sageId = Number(params.id);
  const isValidId = Number.isInteger(sageId) && sageId > 0;

  return (
    <div className="app">
      <AppBar title="论鱼" logoSrc={logoUrl} />
      <div className="scroll">
        <div className="ly-page">
          <h1 className="ly-section__title">私聊</h1>
          <p className="ly-notice__text">
            {isValidId ? '这一位的私聊页还在准备，先回首页看看其他智者。' : '没有这一位智者。'}
          </p>
          <div className="ly-notice__actions">
            <Link className="ly-btn ly-btn--ghost" to="/">
              回首页
            </Link>
          </div>
        </div>
      </div>
    </div>
  );
}
