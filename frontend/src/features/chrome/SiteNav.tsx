import type { ReactNode } from 'react';

export type SiteNavProps = {
  graphLabel?: string;
  homeSlug?: string;
  onNavigateHome: () => void;
  onAllPages: () => void;
  onCategories: () => void;
  onMap: () => void;
  onRandom: () => void;
  onRecentChanges: () => void;
  onToggleGraph: () => void;
  graphVisible: boolean;
  tocSlot?: ReactNode;
  children?: ReactNode;
};

type SiteNavLink = {
  href: string;
  label: string;
  active: boolean;
  onClick: () => void;
};

export function SiteNav({
  graphLabel = 'Связи',
  onNavigateHome,
  onAllPages,
  onCategories,
  onMap,
  onRandom,
  onRecentChanges,
  onToggleGraph,
  graphVisible,
  tocSlot,
  children,
}: SiteNavProps) {
  const pathname = currentPathname();
  const links: SiteNavLink[] = [
    { href: '/', label: 'Главная', active: pathname === '/', onClick: onNavigateHome },
    { href: '/pages', label: 'Все страницы', active: pathname === '/pages', onClick: onAllPages },
    {
      href: '/categories',
      label: 'Категории',
      active: pathname === '/categories' || pathname.startsWith('/categories/'),
      onClick: onCategories,
    },
    {
      href: '/map',
      label: 'Карта мира',
      active: pathname === '/map',
      onClick: onMap,
    },
    {
      href: '/pages',
      label: 'Случайная страница',
      active: false,
      onClick: onRandom,
    },
    {
      href: '/recent',
      label: 'Свежие правки',
      active: pathname === '/recent',
      onClick: onRecentChanges,
    },
  ];

  return (
    <nav className="wiki-rail" aria-label="Навигация">
      <div className="wiki-rail-nav">
        {links.map((link) => (
          <a
            aria-current={link.active ? 'page' : undefined}
            className={link.active ? 'is-active' : undefined}
            href={link.href}
            key={link.label}
            onClick={(event) => {
              event.preventDefault();
              link.onClick();
            }}
          >
            {link.label}
          </a>
        ))}

        <button aria-pressed={graphVisible} type="button" onClick={onToggleGraph}>
          {graphLabel}
        </button>
      </div>

      {children}
      {tocSlot}
    </nav>
  );
}

function currentPathname(): string {
  if (typeof window === 'undefined') {
    return '';
  }

  return window.location.pathname;
}
