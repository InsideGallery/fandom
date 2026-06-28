import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import type { PageGraph, PageRead, PageSummary } from '@/api/client';
import { WikiApiError, wikiApiClient } from '@/api/client';
import { ASSETS, LIMITS, SITE } from '@/config';
import { RecentChanges } from '@/features/activity/RecentChanges';
import { Stats } from '@/features/activity/Stats';
import { useAuthContext } from '@/features/auth/AuthContext';
import { ChangePasswordPage, LoginPage, RegisterPage } from '@/features/auth/AuthPages';
import { AuthPanel } from '@/features/auth/AuthPanel';
import { AllPages } from '@/features/browse/AllPages';
import { CategoryIndex } from '@/features/categories/CategoryIndex';
import { CategoryView } from '@/features/categories/CategoryView';
import { SiteNav } from '@/features/chrome/SiteNav';
import { TopBar } from '@/features/chrome/TopBar';
import { GraphPanel } from '@/features/graph/GraphPanel';
import { RevisionHistory } from '@/features/history/RevisionHistory';
import { MapPreview } from '@/features/map/MapPreview';
import { MapView } from '@/features/map/MapView';
import { AuditLog } from '@/features/moderation/AuditLog';
import { ModerationDashboard } from '@/features/moderation/ModerationDashboard';
import { hasModeratorScope } from '@/features/moderation/permissions';
import { NotificationsBell } from '@/features/notifications/NotificationsBell';
import { ProposeEditor } from '@/features/propose/ProposeEditor';
import { usePendingProposals } from '@/features/propose/pendingProposals';
import { PageInfoView } from '@/features/reader/PageInfo';
import { ReaderArticle } from '@/features/reader/ReaderArticle';
import { TableOfContents } from '@/features/reader/TableOfContents';
import { Reports } from '@/features/reports/Reports';
import { PageListSidebar, sortPagesByTitle } from '@/features/search/PageListSidebar';
import { WatchedPages } from '@/features/watch/WatchedPages';
import { WatchToggle } from '@/features/watch/WatchToggle';
import type { DictKey } from '@/i18n/en';
import { useT } from '@/i18n/LocaleProvider';

import { buildPath, defaultLang, matchRoute, type Route } from './routes';

const pageDateFormatter = new Intl.DateTimeFormat('ru', {
  dateStyle: 'medium',
  timeStyle: 'short',
});

function AppShell() {
  const t = useT();
  const initialRoute = readCurrentRoute();
  const auth = useAuthContext();
  const { proposals: pendingProposals, rememberProposal } = usePendingProposals(auth.account?.id);
  const [route, setRoute] = useState<Route>(() => initialRoute);
  const [activeSlug, setActiveSlug] = useState<string | null>(() => routeSlug(initialRoute));
  const [contentLang, setContentLang] = useState<string>(() => routeLang(initialRoute));
  const [pageList, setPageList] = useState<PageSummary[]>([]);
  const [pageListError, setPageListError] = useState<string | null>(null);
  const [activePage, setActivePage] = useState<PageRead | null>(null);
  const [readerError, setReaderError] = useState<string | null>(null);
  const [pageMissing, setPageMissing] = useState<{ slug: string; lang: string } | null>(null);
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
  const homeSlug = mainPageSlug || sortedPages[0]?.slug;
  const sidebarPages = query.trim() && searchResults ? searchResults : sortedPages;
  // Suppress account until token validation resolves to avoid a flash of stale auth state.
  const validatedAccount = auth.status !== 'loading' ? auth.account : null;
  const canModerate = hasModeratorScope(validatedAccount);
  const relationsLabel = t('nav_relations');
  const graphToggleLabel = pageGraph
    ? `${relationsLabel} ${pageGraph.center.outbound_count}/${pageGraph.center.inbound_count}`
    : relationsLabel;

  const navigateToRoute = useCallback(
    (nextRoute: Route) => {
      const nextPath = buildPath(nextRoute, homeSlug, contentLang);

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
      const nextRoute: Route = { kind: 'reader', slug, lang: contentLang };
      const nextPath = buildPath(nextRoute, homeSlug, contentLang);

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
    wikiApiClient.randomPage(contentLang).then(
      (page) => navigateTo(page.slug),
      () => {
        if (sortedPages.length > 0) {
          const page = sortedPages[Math.floor(Math.random() * sortedPages.length)];
          if (page) navigateTo(page.slug);
        }
      },
    );
  }, [navigateTo, contentLang, sortedPages]);

  const navigateLang = useCallback(
    (lang: string, slug: string) => {
      const nextRoute: Route = { kind: 'reader', slug, lang };
      const nextPath = buildPath(nextRoute, homeSlug, lang);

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

        if (!routeSlug(matchRoute(window.location.pathname)) && pages[0]) {
          setActiveSlug((prev) => prev || pages[0].slug);
        }
      } catch (error) {
        if (!cancelled) {
          setPageListError(errorMessage(error, t('error_load_pages')));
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
  }, [contentLang, t]);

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

          if (!routeSlug(matchRoute(window.location.pathname))) {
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
      const nextRoute = readCurrentRoute();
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
      setPageMissing(null);
      return;
    }

    let cancelled = false;
    const redirectNo = redirectNoRef.current;
    redirectNoRef.current = false;

    async function loadPage(slug: string) {
      setIsLoadingPage(true);
      setReaderError(null);
      setPageMissing(null);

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
          if (error instanceof WikiApiError && error.status === 404) {
            setPageMissing({ slug, lang: contentLang });
          } else {
            setReaderError(errorMessage(error, t('error_load_page')));
          }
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
  }, [activeSlug, contentLang, t]);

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
          setGraphError(errorMessage(error, t('error_load_graph')));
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
  }, [activeSlug, contentLang, t]);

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
          setSearchError(errorMessage(error, t('error_search')));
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
  }, [query, contentLang, t]);

  return (
    <>
      <TopBar
        query={query}
        onQueryChange={setQuery}
        onNavigateHome={navigateHome}
        onCreatePage={validatedAccount ? () => navigateToRoute({ kind: 'newProposal' }) : undefined}
        personalTools={
          <>
            <NotificationsBell />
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
          </>
        }
      />
      <div className={`site-shell${showGraph ? ' has-meta' : ''}`} data-testid="site-shell">
        <SiteNav
          graphLabel={graphToggleLabel}
          homeSlug={homeSlug}
          graphVisible={showGraph}
          tocSlot={activePage ? <TableOfContents headings={activePage.headings} /> : undefined}
          onAllPages={() => navigateToRoute({ kind: 'all', lang: contentLang })}
          onCategories={() => navigateToRoute({ kind: 'categories' })}
          onMap={() => navigateToRoute({ kind: 'map' })}
          onNavigateHome={navigateHome}
          onRandom={navigateRandomPage}
          onRecentChanges={() => navigateToRoute({ kind: 'recentChanges' })}
          onReports={() => navigateToRoute({ kind: 'reports' })}
          onStats={() => navigateToRoute({ kind: 'stats' })}
          onWatchlist={
            validatedAccount ? () => navigateToRoute({ kind: 'watchedPages' }) : undefined
          }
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
              onAuditLog={() => navigateToRoute({ kind: 'auditLog' })}
            />
          ) : null}

          {route.kind === 'auditLog' ? (
            <AuditLog
              onLogin={() => navigateToRoute({ kind: 'login' })}
              onRegister={() => navigateToRoute({ kind: 'register' })}
            />
          ) : null}

          {route.kind === 'allPages' ? (
            <PageIndexView
              error={pageListError}
              homeSlug={homeSlug}
              isLoading={isLoadingPages}
              lang={contentLang}
              pages={sortedPages}
              variant="default"
              onNavigate={navigateTo}
            />
          ) : null}

          {route.kind === 'all' ? (
            <AllPages
              homeSlug={homeSlug}
              lang={route.lang}
              prefix={route.prefix}
              onNavigate={navigateTo}
              onSelectPrefix={(prefix) =>
                navigateToRoute({ kind: 'all', lang: route.lang, prefix })
              }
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

          {route.kind === 'recentChanges' ? <RecentChanges onNavigate={navigateTo} /> : null}

          {route.kind === 'reports' ? <Reports onNavigate={navigateTo} /> : null}

          {route.kind === 'stats' ? <Stats /> : null}

          {route.kind === 'watchedPages' ? (
            <WatchedPages
              onNavigate={(slug, lang) => {
                setContentLang(lang);
                navigateTo(slug);
              }}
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
              mapPreviewSlot={<MapPreview onNavigate={() => navigateToRoute({ kind: 'map' })} />}
              watchSlot={activePage?.id ? <WatchToggle pageID={activePage.id} /> : undefined}
              outboundIds={pageGraph?.graph.adjacency[pageGraph.center.id] ?? []}
              page={activePage}
              pageMissingSlug={pageMissing?.slug}
              relevant={pageGraph?.relevant ?? []}
              onCreateMissingPage={
                pageMissing
                  ? () => {
                      if (validatedAccount) {
                        navigateToRoute({
                          kind: 'newProposal',
                          slug: pageMissing.slug,
                          title: humanizeSlug(pageMissing.slug),
                        });
                      } else {
                        navigateToRoute({ kind: 'login' });
                      }
                    }
                  : undefined
              }
              onEdit={(page) =>
                navigateToRoute({ kind: 'editProposal', slug: page.slug, lang: contentLang })
              }
              onHistory={(page) =>
                navigateToRoute({ kind: 'history', slug: page.slug, lang: contentLang })
              }
              onInfo={(page) =>
                navigateToRoute({ kind: 'pageInfo', slug: page.slug, lang: contentLang })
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

          {route.kind === 'pageInfo' ? (
            <PageInfoView
              lang={route.lang}
              slug={route.slug}
              onBack={() => navigateToRoute({ kind: 'reader', slug: route.slug, lang: route.lang })}
            />
          ) : null}

          {route.kind === 'map' ? <MapView lang={contentLang} onNavigate={navigateTo} /> : null}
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
  error?: string | null;
  homeSlug?: string;
  isLoading: boolean;
  lang?: string;
  pages: PageSummary[];
  variant?: 'default' | 'recent';
  onNavigate: (slug: string) => void;
};

function PageIndexView({
  error,
  homeSlug,
  isLoading,
  lang,
  pages,
  variant = 'default',
  onNavigate,
}: PageIndexViewProps) {
  const t = useT();
  const title = variant === 'recent' ? t('page_index_recent') : t('page_index_all');
  const emptyText = variant === 'recent' ? t('page_index_recent_empty') : t('page_index_empty');

  return (
    <article className="note page-index" data-testid="page-index">
      <header className="note-header">
        <div className="note-kicker">
          <span>
            {pages.length === 1
              ? t('page_index_page_count_one')
              : t('page_index_page_count_many', { count: pages.length })}
          </span>
        </div>
        <h1>{title}</h1>
      </header>

      {isLoading ? <div className="empty-note">{t('page_index_loading')}</div> : null}
      {!isLoading && error ? <div className="empty-note">{error}</div> : null}
      {!isLoading && !error && pages.length === 0 ? (
        <div className="empty-note">{emptyText}</div>
      ) : null}
      {!isLoading && !error && pages.length > 0 ? (
        <ul className="page-index-list">
          {pages.map((page) => (
            <li key={page.id || page.slug}>
              <a
                href={buildPath(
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
                <span>{pageMeta(page, variant, t)}</span>
              </a>
            </li>
          ))}
        </ul>
      ) : null}
    </article>
  );
}

function readCurrentRoute(): Route {
  const route = matchRoute(window.location.pathname);
  if (route.kind === 'newProposal') {
    const params = new URLSearchParams(window.location.search);
    return {
      ...route,
      slug: params.get('slug')?.trim() || undefined,
      title: params.get('title')?.trim() || undefined,
    };
  }
  if (route.kind === 'all') {
    const params = new URLSearchParams(window.location.search);
    const prefix = params.get('prefix')?.trim() || undefined;
    return { ...route, prefix };
  }
  return route;
}

function pageMeta(
  page: PageSummary,
  variant: PageIndexViewProps['variant'],
  t: (key: DictKey, vars?: Record<string, string | number>) => string,
): string {
  if (variant === 'recent') {
    return t('page_index_updated', { date: formatPageDate(page.updated_at) });
  }

  if (page.is_stub) {
    return t('page_index_stub');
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

function routeSlug(route: Route): string | null {
  if (route.kind === 'reader') {
    return route.slug;
  }

  if (route.kind === 'editProposal') {
    return route.slug;
  }

  if (route.kind === 'history') {
    return route.slug;
  }

  if (route.kind === 'pageInfo') {
    return route.slug;
  }

  return null;
}

function routeLang(route: Route): string {
  if (
    route.kind === 'reader' ||
    route.kind === 'editProposal' ||
    route.kind === 'history' ||
    route.kind === 'pageInfo' ||
    route.kind === 'all'
  ) {
    return route.lang;
  }

  return defaultLang;
}

function currentLocationPath(): string {
  return `${window.location.pathname}${window.location.search}`;
}

function errorMessage(error: unknown, fallback: string): string {
  if (error instanceof Error && error.message) {
    return error.message;
  }

  return fallback;
}

function humanizeSlug(slug: string): string {
  return slug.replace(/[-_]/g, ' ');
}

export default AppShell;
