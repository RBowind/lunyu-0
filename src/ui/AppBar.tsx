import type { ReactNode } from 'react';

export function AppBar({
  title,
  logoSrc,
  right,
}: {
  title: string;
  logoSrc: string;
  right?: ReactNode;
}) {
  return (
    <header className="ly-appbar ly-appbar--home">
      <span>
        <img className="ly-appbar__logo" src={logoSrc} alt="" width={24} height={24} />
      </span>
      <span className="ly-appbar__title">{title}</span>
      <span className="ly-appbar__slot">{right}</span>
    </header>
  );
}
