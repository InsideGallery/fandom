import type { PageSummary } from '@/api/client';

export type PageListSidebarProps = {
  activeSlug?: string;
  homeSlug?: string;
  isLoading?: boolean;
  isSearching?: boolean;
  pages: PageSummary[];
  query: string;
  searchError?: string | null;
  totalPages?: number;
  onNavigate: (slug: string) => void;
};

const russianCollator = new Intl.Collator('ru', {
  numeric: true,
  sensitivity: 'base',
});

export function PageListSidebar({
  activeSlug,
  homeSlug,
  isLoading = false,
  isSearching = false,
  pages,
  query,
  searchError,
  totalPages,
  onNavigate,
}: PageListSidebarProps) {
  const visiblePages = filterPages(sortPagesByTitle(pages), query);
  const pageCount = totalPages ?? pages.length;

  return (
    <aside className="sidebar" aria-label="Страницы">
      <nav id="page-list" className="page-list" aria-label="Список страниц">
        {visiblePages.map((page) => (
          <a
            aria-current={page.slug === activeSlug ? 'page' : undefined}
            className={`page-link${page.slug === activeSlug ? ' is-active' : ''}`}
            href={pageHref(page.slug, homeSlug)}
            key={page.id || page.slug}
            onClick={(event) => {
              event.preventDefault();
              onNavigate(page.slug);
            }}
          >
            <strong>{page.title}</strong>
            <span>{page.is_stub ? 'stub' : page.media_urls.length}</span>
          </a>
        ))}
      </nav>

      {!isLoading && visiblePages.length === 0 ? (
        <div className="page-list-empty">Ничего не найдено.</div>
      ) : null}

      <div className="sidebar-meta">
        <span>{pageCount === 1 ? '1 страница' : `${pageCount} страниц`}</span>
        {isLoading ? <span>Загрузка</span> : null}
        {isSearching ? <span>Поиск</span> : null}
        {searchError ? <span className="sidebar-error">{searchError}</span> : null}
      </div>
    </aside>
  );
}

export function sortPagesByTitle(pages: PageSummary[]): PageSummary[] {
  return [...pages].sort((left, right) => {
    const byTitle = russianCollator.compare(left.title, right.title);

    if (byTitle !== 0) {
      return byTitle;
    }

    return russianCollator.compare(left.slug, right.slug);
  });
}

export function filterPages(pages: PageSummary[], query: string): PageSummary[] {
  const needle = query.trim().toLocaleLowerCase('ru');

  if (!needle) {
    return pages;
  }

  return pages.filter((page) => {
    const haystack = `${page.title} ${page.slug}`.toLocaleLowerCase('ru');

    return haystack.includes(needle);
  });
}

function pageHref(slug: string, homeSlug?: string): string {
  if (slug === homeSlug) {
    return '/';
  }

  return `/pages/${encodeURIComponent(slug)}`;
}
