import { Link } from 'react-router';
import { BalanceBadge, useViewer } from '../../account/ui';

function BackIcon() {
  return (
    <svg className="od-icon" viewBox="0 0 20 20" aria-hidden="true" focusable="false">
      <path d="M12.5 4.5 7 10l5.5 5.5" />
    </svg>
  );
}

export function ConversationAppBar({ title }: { title: string }) {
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
