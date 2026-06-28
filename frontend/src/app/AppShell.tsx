import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import type { PageGraph, PageRead, PageSummary } from '@/api/client';
import { wikiApiClient } from '@/api/client';
import { ASSETS, LIMITS, SITE } from '@/config';
import { useAuthContext } from '@/features/auth/AuthContext';
import { ChangePasswordPage, LoginPage, RegisterPage } from '@/features/auth/AuthPages';
import { AuthPanel } from '@/features/auth/AuthPanel';
import { CategoryIndex } from '@/features/categories/CategoryIndex';
import { CategoryView } from '@/features/categories/CategoryView';
import { SiteNav } from '@/features/chrome/SiteNav';
import { TopBar } from '@/features/chrome/TopBar';
import { GraphPanel } from '@/features/graph/GraphPanel';
import { RevisionHistory } from '@/features/history/RevisionHistory';
import { ModerationDashboard } from '@/features/moderation/ModerationDashboard';
import { hasModeratorScope } from '@/features/moderation/permissions';
import { ProposeEditor } from '@/features/propose/ProposeEditor';
import { usePendingProposals } from '@/features/propose/pendingProposals';
import { ReaderArticle } from '@/features/reader/ReaderArticle';
import { TableOfContents } from '@/features/reader/TableOfContents';
import { PageListSidebar, sortPagesByTitle } from '@/features/search/PageListSidebar';

const pageDateFormatter = new Intl.DateTimeFormat('ru', {
  dateStyle: 'medium',
  timeStyle: 'short',
});

const defaultLang = 'ru';

type AppRoute =
  | { kind: 'reader'; slug: string | null; lang: string }
  | { kind: 'allPages' }
  | { kind: 'categories' }
  | { kind: 'category'; name: string }
  | { kind: 'recentChanges' }
  | { kind: 'login' }
  | { kind: 'register' }
  | { kind: 'changePassword' }
  | {
      kind: 'newProposal';
      slug?: string;
      title?: string;
      language?: string;
      translationGroup?: string;
    }
  | { kind: 'editProposal'; slug: string; lang: string }
  | { kind: 'history'; slug: string; lang: string; revisionID?: string }
  | { kind: 'moderation'; proposalID: string | null };

function AppShell() {
  const initialRoute = readRouteFromLocation();
  const auth = useAuthContext();
  const { proposals: pendingProposals, rememberProposal } = usePendingProposals(auth.account?.id);
  const [route, setRoute] = useState<AppRoute>(() => initialRoute);
  const [activeSlug, setActiveSlug] = useState<string | null>(() => routeSlug(initialRoute));
  const [contentLang, setContentLang] = useState<string>(() => routeLang(initialRoute));
  const [pageList, setPageList] = useState<PageSummary[]>([]);
  const [pageListError, setPageListError] = useState<string | null>(null);
  const [activePage, setActivePage] = useState<PageRead | null>(null);
  const [readerError, setReaderError] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [searchResults, setSearchResults] = useState<PageSummary[] | null>(null);
  const [pageGraph, setPageGraph] = useState<PageGraph | null>(null);
  const [searchError, setSearchError] = useState<string | null>(null);
  const [graphError, setGraphError] = useState<string | null>(null);
  const [isLoadingPages, setIsLoadingPages] = useState(true);
  const [isLoadingPage, setIsLoadingPage] = useState(false);
  const [isLoadingGraph, setIsLoadingGraph] = useState(false);
  const [isSearching, setIsSearching] = useState(false);
  const [showGraph, setShowGraph] = useState(false);
  const [mainPageSlug, setMainPageSlug] = useState<string>('');
  const redirectNoRef = useRef(false);

  const sortedPages = useMemo(() => sortPagesByTitle(pageList), [pageList]);
  const recentPages = useMemo(() => sortPagesByUpdatedDesc(pageList), [pageList]);
  const homeSlug = mainPageSlug || sortedPages[0]?.slug;
  const sidebarPages = query.trim() && searchResults ? searchResults : sortedPages;
  // Suppress account until token validation resolves to avoid a flash of stale auth state.
  const validatedAccount = auth.status !== 'loading' ? auth.account : null;
  const canModerate = hasModeratorScope(validatedAccount);
  const graphToggleLabel = pageGraph
    ? `Связи ${pageGraph.center.outbound_count}/${pageGraph.center.inbound_count}`
    : 'Связи';

  const navigateToRoute = useCallback(
    (nextRoute: AppRoute) => {
      const nextPath = routePath(nextRoute, homeSlug, contentLang);

      if (currentLocationPath() !== nextPath) {
        window.history.pushState(null, '', nextPath);
      }

      setRoute(nextRoute);

      const nextSlug = routeSlug(nextRoute);
      if (nextSlug) {
        setActiveSlug(nextSlug);
      }

      const nextLang = routeLang(nextRoute);
      if (nextLang) {
        setContentLang(nextLang);
      }
    },
    [homeSlug, contentLang],
  );

  const navigateTo = useCallback(
    (slug: string) => {
      const nextRoute: AppRoute = { kind: 'reader', slug, lang: contentLang };
      const nextPath = routePath(nextRoute, homeSlug, contentLang);

      if (currentLocationPath() !== nextPath) {
        window.history.pushState(null, '', nextPath);
      }

      setRoute(nextRoute);
      setActiveSlug(slug);
    },
    [homeSlug, contentLang],
  );

  const navigateHome = useCallback(() => {
    if (homeSlug) {
      navigateTo(homeSlug);
      return;
    }

    navigateToRoute({ kind: 'reader', slug: null, lang: contentLang });
  }, [homeSlug, contentLang, navigateTo, navigateToRoute]);

  const navigateRandomPage = useCallback(() => {
    if (sortedPages.length === 0) {
      return;
    }

    const page = sortedPages[Math.floor(Math.random() * sortedPages.length)];

    if (page) {
      navigateTo(page.slug);
    }
  }, [navigateTo, sortedPages]);

  const navigateLang = useCallback(
    (lang: string, slug: string) => {
      const nextRoute: AppRoute = { kind: 'reader', slug, lang };
      const nextPath = routePath(nextRoute, homeSlug, lang);

      if (currentLocationPath() !== nextPath) {
        window.history.pushState(null, '', nextPath);
      }

      setRoute(nextRoute);
      setActiveSlug(slug);
      setContentLang(lang);
    },
    [homeSlug],
  );

  const navigateNoRedirect = useCallback(
    (slug: string) => {
      redirectNoRef.current = true;
      navigateTo(slug);
    },
    [navigateTo],
  );

  useEffect(() => {
    let cancelled = false;

    async function loadPages() {
      setIsLoadingPages(true);
      setPageListError(null);

      try {
        const result = await wikiApiClient.listPages(contentLang, { limit: LIMITS.pageLimit });

        if (cancelled) {
          return;
        }

        const pages = sortPagesByTitle(result.pages);
        setPageList(pages);

        if (!routeSlug(readRouteFromLocation()) && pages[0]) {
          setActiveSlug((prev) => prev || pages[0].slug);
        }
      } catch (error) {
        if (!cancelled) {
          setPageListError(errorMessage(error, 'Не удалось загрузить список страниц.'));
        }
      } finally {
        if (!cancelled) {
          setIsLoadingPages(false);
        }
      }
    }

    loadPages();

    return () => {
      cancelled = true;
    };
  }, [contentLang]);

  useEffect(() => {
    let cancelled = false;

    async function loadSiteInfo() {
      try {
        const info = await wikiApiClient.getSite();

        if (cancelled) {
          return;
        }

        const slug = info.main_page_slug.trim();

        if (slug) {
          setMainPageSlug(slug);

          if (!routeSlug(readRouteFromLocation())) {
            setActiveSlug(slug);
          }
        }
      } catch {
        /* fall back to sortedPages[0] */
      }
    }

    loadSiteInfo();

    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    const handlePopState = () => {
      const nextRoute = readRouteFromLocation();
      setRoute(nextRoute);
      setActiveSlug(routeSlug(nextRoute) ?? homeSlug ?? null);
      const nextLang = routeLang(nextRoute);
      if (nextLang) {
        setContentLang(nextLang);
      }
    };

    window.addEventListener('popstate', handlePopState);

    return () => window.removeEventListener('popstate', handlePopState);
  }, [homeSlug]);

  useEffect(() => {
    if (!activeSlug && homeSlug) {
      setActiveSlug(homeSlug);
    }
  }, [activeSlug, homeSlug]);

  useEffect(() => {
    if (!activeSlug) {
      setActivePage(null);
      setPageGraph(null);
      return;
    }

    let cancelled = false;
    const redirectNo = redirectNoRef.current;
    redirectNoRef.current = false;

    async function loadPage(slug: string) {
      setIsLoadingPage(true);
      setReaderError(null);

      try {
        const page = await wikiApiClient.getPage(contentLang, slug, { redirectNo });

        if (cancelled) {
          return;
        }

        setActivePage(page);
        document.title = `${page.title} - ${SITE.title}`;

        if (page.redirected_from && !redirectNo) {
          window.history.replaceState(
            null,
            '',
            `/${contentLang}/pages/${encodeURIComponent(page.slug)}`,
          );
        }
      } catch (error) {
        if (!cancelled) {
          setActivePage(null);
          setReaderError(errorMessage(error, 'Не удалось загрузить страницу.'));
        }
      } finally {
        if (!cancelled) {
          setIsLoadingPage(false);
        }
      }
    }

    loadPage(activeSlug);

    return () => {
      cancelled = true;
    };
  }, [activeSlug, contentLang]);

  useEffect(() => {
    if (!activeSlug) {
      setPageGraph(null);
      setGraphError(null);
      setIsLoadingGraph(false);
      return;
    }

    let cancelled = false;

    async function loadPageGraph(slug: string) {
      setIsLoadingGraph(true);
      setGraphError(null);
      setPageGraph(null);

      try {
        const graph = await wikiApiClient.getPageGraph(contentLang, slug);

        if (!cancelled) {
          setPageGraph(graph);
        }
      } catch (error) {
        if (!cancelled) {
          setPageGraph(null);
          setGraphError(errorMessage(error, 'Не удалось загрузить связи.'));
        }
      } finally {
        if (!cancelled) {
          setIsLoadingGraph(false);
        }
      }
    }

    loadPageGraph(activeSlug);

    return () => {
      cancelled = true;
    };
  }, [activeSlug, contentLang]);

  useEffect(() => {
    const trimmedQuery = query.trim();

    if (!trimmedQuery) {
      setSearchResults(null);
      setSearchError(null);
      setIsSearching(false);
      return;
    }

    let cancelled = false;

    async function searchPages() {
      setIsSearching(true);
      setSearchError(null);

      try {
        const result = await wikiApiClient.searchPages(contentLang, {
          q: trimmedQuery,
          limit: LIMITS.pageLimit,
        });

        if (!cancelled) {
          setSearchResults(sortPagesByTitle(result.pages));
        }
      } catch (error) {
        if (!cancelled) {
          setSearchResults(null);
          setSearchError(errorMessage(error, 'Поиск недоступен.'));
        }
      } finally {
        if (!cancelled) {
          setIsSearching(false);
        }
      }
    }

    searchPages();

    return () => {
      cancelled = true;
    };
  }, [query, contentLang]);

  return (
    <>
      <TopBar
        query={query}
        onQueryChange={setQuery}
        onNavigateHome={navigateHome}
        personalTools={
          <AuthPanel
            account={validatedAccount}
            canModerate={canModerate}
            pendingProposals={pendingProposals}
            variant="bar"
            onLogin={() => navigateToRoute({ kind: 'login' })}
            onLogout={auth.logout}
            onModeration={() => navigateToRoute({ kind: 'moderation', proposalID: null })}
            onPasswordChange={() => navigateToRoute({ kind: 'changePassword' })}
            onPropose={() => navigateToRoute({ kind: 'newProposal' })}
            onRegister={() => navigateToRoute({ kind: 'register' })}
          />
        }
      />

      <div className={`site-shell${showGraph ? ' has-meta' : ''}`} data-testid="site-shell">
        <SiteNav
          graphLabel={graphToggleLabel}
          homeSlug={homeSlug}
          graphVisible={showGraph}
          tocSlot={activePage ? <TableOfContents headings={activePage.headings} /> : undefined}
          onAllPages={() => navigateToRoute({ kind: 'allPages' })}
          onCategories={() => navigateToRoute({ kind: 'categories' })}
          onNavigateHome={navigateHome}
          onRandom={navigateRandomPage}
          onRecentChanges={() => navigateToRoute({ kind: 'recentChanges' })}
          onToggleGraph={() => setShowGraph((visible) => !visible)}
        >
          <PageListSidebar
            activeSlug={activePage?.slug ?? activeSlug ?? undefined}
            homeSlug={homeSlug}
            isLoading={isLoadingPages}
            isSearching={isSearching}
            pages={sidebarPages}
            query={query}
            searchError={searchError ?? pageListError}
            totalPages={sortedPages.length}
            onNavigate={navigateTo}
          />
        </SiteNav>

        <main className="reader" data-testid="reader-panel">
          {route.kind === 'login' ? (
            <LoginPage
              onRegisterLink={() => navigateToRoute({ kind: 'register' })}
              onSuccess={() => navigateToRoute({ kind: 'newProposal' })}
            />
          ) : null}

          {route.kind === 'register' ? (
            <RegisterPage
              onLoginLink={() => navigateToRoute({ kind: 'login' })}
              onSuccess={() => navigateToRoute({ kind: 'newProposal' })}
            />
          ) : null}

          {route.kind === 'changePassword' ? (
            <ChangePasswordPage
              onCancel={() =>
                activeSlug
                  ? navigateToRoute({ kind: 'reader', slug: activeSlug, lang: contentLang })
                  : undefined
              }
              onLoginLink={() => navigateToRoute({ kind: 'login' })}
            />
          ) : null}

          {route.kind === 'newProposal' ? (
            <ProposeEditor
              initialSlug={route.slug}
              initialTitle={route.title}
              language={route.language}
              translationGroup={route.translationGroup}
              mode="new"
              onCancel={() =>
                activeSlug
                  ? navigateToRoute({ kind: 'reader', slug: activeSlug, lang: contentLang })
                  : undefined
              }
              onLogin={() => navigateToRoute({ kind: 'login' })}
              onRegister={() => navigateToRoute({ kind: 'register' })}
              onSubmitted={rememberProposal}
            />
          ) : null}

          {route.kind === 'editProposal' ? (
            <ProposeEditor
              isPageLoading={isLoadingPages || isLoadingPage}
              mode="edit"
              page={activePage}
              onCancel={() =>
                activeSlug
                  ? navigateToRoute({ kind: 'reader', slug: activeSlug, lang: contentLang })
                  : undefined
              }
              onLogin={() => navigateToRoute({ kind: 'login' })}
              onRegister={() => navigateToRoute({ kind: 'register' })}
              onSubmitted={rememberProposal}
            />
          ) : null}

          {route.kind === 'moderation' ? (
            <ModerationDashboard
              selectedProposalID={route.proposalID}
              onLogin={() => navigateToRoute({ kind: 'login' })}
              onRegister={() => navigateToRoute({ kind: 'register' })}
              onSelectProposal={(proposalID) => navigateToRoute({ kind: 'moderation', proposalID })}
            />
          ) : null}

          {route.kind === 'allPages' ? (
            <PageIndexView
              emptyText="Пока нет опубликованных страниц."
              error={pageListError}
              homeSlug={homeSlug}
              isLoading={isLoadingPages}
              lang={contentLang}
              pages={sortedPages}
              title="Все страницы"
              onNavigate={navigateTo}
            />
          ) : null}

          {route.kind === 'categories' ? (
            <CategoryIndex
              lang={contentLang}
              onNavigate={(name) => navigateToRoute({ kind: 'category', name })}
            />
          ) : null}

          {route.kind === 'category' ? (
            <CategoryView lang={contentLang} name={route.name} onNavigate={navigateTo} />
          ) : null}

          {route.kind === 'recentChanges' ? (
            <PageIndexView
              emptyText="Свежих правок пока нет."
              error={pageListError}
              homeSlug={homeSlug}
              isLoading={isLoadingPages}
              lang={contentLang}
              pages={recentPages}
              title="Свежие правки"
              variant="recent"
              onNavigate={navigateTo}
            />
          ) : null}

          {route.kind === 'reader' ? (
            <ReaderArticle
              activeSlug={activeSlug ?? undefined}
              backlinks={pageGraph?.backlinks ?? []}
              currentLang={contentLang}
              error={readerError}
              fallbackCoverImage={ASSETS.storyCover}
              homeSlug={homeSlug}
              isLoading={isLoadingPages || isLoadingPage}
              outboundIds={pageGraph?.graph.adjacency[pageGraph.center.id] ?? []}
              page={activePage}
              relevant={pageGraph?.relevant ?? []}
              onEdit={(page) =>
                navigateToRoute({ kind: 'editProposal', slug: page.slug, lang: contentLang })
              }
              onHistory={(page) =>
                navigateToRoute({ kind: 'history', slug: page.slug, lang: contentLang })
              }
              onNavigate={navigateTo}
              onNavigateCategory={(name) => navigateToRoute({ kind: 'category', name })}
              onNavigateLang={navigateLang}
              onNavigateNoRedirect={navigateNoRedirect}
              onProposeMissing={(defaults) => navigateToRoute({ kind: 'newProposal', ...defaults })}
            />
          ) : null}

          {route.kind === 'history' ? (
            <RevisionHistory
              lang={route.lang}
              slug={route.slug}
              revisionID={route.revisionID}
              currentMarkdown={activePage?.markdown}
              onBack={() => navigateToRoute({ kind: 'reader', slug: route.slug, lang: route.lang })}
              onSelectRevision={(revisionID) =>
                navigateToRoute({ kind: 'history', slug: route.slug, lang: route.lang, revisionID })
              }
            />
          ) : null}
        </main>

        {showGraph ? (
          <GraphPanel
            error={graphError}
            isLoading={isLoadingGraph}
            pageGraph={pageGraph}
            onClose={() => setShowGraph(false)}
            onNavigate={navigateTo}
          />
        ) : null}
      </div>
    </>
  );
}

type PageIndexViewProps = {
  emptyText: string;
  error?: string | null;
  homeSlug?: string;
  isLoading: boolean;
  lang?: string;
  pages: PageSummary[];
  title: string;
  variant?: 'default' | 'recent';
  onNavigate: (slug: string) => void;
};

function PageIndexView({
  emptyText,
  error,
  homeSlug,
  isLoading,
  lang,
  pages,
  title,
  variant = 'default',
  onNavigate,
}: PageIndexViewProps) {
  return (
    <article className="note page-index" data-testid="page-index">
      <header className="note-header">
        <div className="note-kicker">
          <span>{pages.length === 1 ? '1 страница' : `${pages.length} страниц`}</span>
        </div>
        <h1>{title}</h1>
      </header>

      {isLoading ? <div className="empty-note">Загрузка страниц.</div> : null}
      {!isLoading && error ? <div className="empty-note">{error}</div> : null}
      {!isLoading && !error && pages.length === 0 ? (
        <div className="empty-note">{emptyText}</div>
      ) : null}
      {!isLoading && !error && pages.length > 0 ? (
        <ul className="page-index-list">
          {pages.map((page) => (
            <li key={page.id || page.slug}>
              <a
                href={routePath(
                  { kind: 'reader', slug: page.slug, lang: lang ?? defaultLang },
                  homeSlug,
                  lang,
                )}
                onClick={(event) => {
                  event.preventDefault();
                  onNavigate(page.slug);
                }}
              >
                <strong>{page.title}</strong>
                <span>{pageMeta(page, variant)}</span>
              </a>
            </li>
          ))}
        </ul>
      ) : null}
    </article>
  );
}

function readRouteFromLocation(): AppRoute {
  const pathname = window.location.pathname;

  if (pathname === '/login') {
    return { kind: 'login' };
  }

  if (pathname === '/register') {
    return { kind: 'register' };
  }

  if (pathname === '/account/password') {
    return { kind: 'changePassword' };
  }

  if (pathname === '/pages') {
    return { kind: 'allPages' };
  }

  if (pathname === '/categories') {
    return { kind: 'categories' };
  }

  const categoryMatch = pathname.match(/^\/categories\/([^/]+)$/);
  if (categoryMatch?.[1]) {
    return { kind: 'category', name: decodeURIComponent(categoryMatch[1]) };
  }

  if (pathname === '/recent') {
    return { kind: 'recentChanges' };
  }

  if (pathname === '/propose') {
    const params = new URLSearchParams(window.location.search);
    const slug = params.get('slug')?.trim() || undefined;
    const title = params.get('title')?.trim() || undefined;

    return { kind: 'newProposal', slug, title };
  }

  if (pathname === '/moderation') {
    return { kind: 'moderation', proposalID: null };
  }

  const moderationMatch = pathname.match(/^\/moderation\/proposals\/([^/]+)$/);
  if (moderationMatch?.[1]) {
    return { kind: 'moderation', proposalID: decodeSlug(moderationMatch[1]) };
  }

  const langEditMatch = pathname.match(/^\/([a-z]{2})\/pages\/([^/]+)\/edit$/);
  if (langEditMatch?.[1] && langEditMatch?.[2]) {
    return { kind: 'editProposal', slug: decodeSlug(langEditMatch[2]), lang: langEditMatch[1] };
  }

  const langHistoryRevisionMatch = pathname.match(
    /^\/([a-z]{2})\/pages\/([^/]+)\/history\/([^/]+)$/,
  );
  if (
    langHistoryRevisionMatch?.[1] &&
    langHistoryRevisionMatch?.[2] &&
    langHistoryRevisionMatch?.[3]
  ) {
    return {
      kind: 'history',
      slug: decodeSlug(langHistoryRevisionMatch[2]),
      lang: langHistoryRevisionMatch[1],
      revisionID: decodeSlug(langHistoryRevisionMatch[3]),
    };
  }

  const langHistoryMatch = pathname.match(/^\/([a-z]{2})\/pages\/([^/]+)\/history$/);
  if (langHistoryMatch?.[1] && langHistoryMatch?.[2]) {
    return {
      kind: 'history',
      slug: decodeSlug(langHistoryMatch[2]),
      lang: langHistoryMatch[1],
    };
  }

  const langPageMatch = pathname.match(/^\/([a-z]{2})\/pages\/([^/]+)$/);
  if (langPageMatch?.[1] && langPageMatch?.[2]) {
    return { kind: 'reader', slug: decodeSlug(langPageMatch[2]), lang: langPageMatch[1] };
  }

  const langRootMatch = pathname.match(/^\/([a-z]{2})\/?$/);
  if (langRootMatch?.[1]) {
    return { kind: 'reader', slug: null, lang: langRootMatch[1] };
  }

  return { kind: 'reader', slug: null, lang: defaultLang };
}

function sortPagesByUpdatedDesc(pages: PageSummary[]): PageSummary[] {
  return sortPagesByTitle(pages).sort((left, right) => {
    const byUpdated = timestamp(right.updated_at) - timestamp(left.updated_at);

    if (byUpdated !== 0) {
      return byUpdated;
    }

    return 0;
  });
}

function pageMeta(page: PageSummary, variant: PageIndexViewProps['variant']): string {
  if (variant === 'recent') {
    return `Обновлено ${formatPageDate(page.updated_at)}`;
  }

  if (page.is_stub) {
    return 'stub';
  }

  return page.slug;
}

function formatPageDate(value: string): string {
  const date = new Date(value);

  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return pageDateFormatter.format(date);
}

function timestamp(value: string): number {
  const parsed = Date.parse(value);

  return Number.isNaN(parsed) ? 0 : parsed;
}

function routeSlug(route: AppRoute): string | null {
  if (route.kind === 'reader') {
    return route.slug;
  }

  if (route.kind === 'editProposal') {
    return route.slug;
  }

  if (route.kind === 'history') {
    return route.slug;
  }

  return null;
}

function routeLang(route: AppRoute): string {
  if (route.kind === 'reader' || route.kind === 'editProposal' || route.kind === 'history') {
    return route.lang;
  }

  return defaultLang;
}

function routePath(route: AppRoute, homeSlug?: string, contentLang?: string): string {
  const lang = contentLang ?? defaultLang;

  switch (route.kind) {
    case 'allPages':
      return '/pages';
    case 'categories':
      return '/categories';
    case 'category':
      return `/categories/${encodeURIComponent(route.name)}`;
    case 'recentChanges':
      return '/recent';
    case 'login':
      return '/login';
    case 'register':
      return '/register';
    case 'changePassword':
      return '/account/password';
    case 'newProposal':
      return proposalPath(route);
    case 'editProposal':
      return `/${route.lang}/pages/${encodeURIComponent(route.slug)}/edit`;
    case 'history':
      if (route.revisionID) {
        return `/${route.lang}/pages/${encodeURIComponent(route.slug)}/history/${encodeURIComponent(route.revisionID)}`;
      }

      return `/${route.lang}/pages/${encodeURIComponent(route.slug)}/history`;
    case 'moderation':
      if (!route.proposalID) {
        return '/moderation';
      }

      return `/moderation/proposals/${encodeURIComponent(route.proposalID)}`;
    case 'reader':
      if (!route.slug || route.slug === homeSlug) {
        return `/${lang}/`;
      }

      return `/${route.lang}/pages/${encodeURIComponent(route.slug)}`;
  }
}

function proposalPath(route: Extract<AppRoute, { kind: 'newProposal' }>): string {
  const params = new URLSearchParams();

  if (route.slug) {
    params.set('slug', route.slug);
  }

  if (route.title) {
    params.set('title', route.title);
  }

  const query = params.toString();

  return query ? `/propose?${query}` : '/propose';
}

function currentLocationPath(): string {
  return `${window.location.pathname}${window.location.search}`;
}

function decodeSlug(value: string): string {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

function errorMessage(error: unknown, fallback: string): string {
  if (error instanceof Error && error.message) {
    return error.message;
  }

  return fallback;
}

export default AppShell;
