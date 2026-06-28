import type { ReactNode } from 'react';

import { SITE } from '@/config';
import { useT } from '@/i18n/LocaleProvider';

export type TopBarProps = {
  query: string;
  onQueryChange: (query: string) => void;
  brandHref?: string;
  onNavigateHome: () => void;
  personalTools: ReactNode;
};

export function TopBar({
  query,
  onQueryChange,
  brandHref = '/',
  onNavigateHome,
  personalTools,
}: TopBarProps) {
  const t = useT();

  return (
    <header className="global-bar">
      <a
        className="brand"
        href={brandHref}
        aria-label={SITE.title}
        onClick={(event) => {
          event.preventDefault();
          onNavigateHome();
        }}
      >
        <span>{SITE.brandPrimary}</span>
        <strong>{SITE.brandSecondary}</strong>
      </a>

      <label className="search-box">
        <span>{t('search_placeholder')}</span>
        <input
          value={query}
          type="search"
          autoComplete="off"
          onChange={(event) => onQueryChange(event.target.value)}
        />
      </label>

      {personalTools}
    </header>
  );
}
