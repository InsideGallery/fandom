import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  ApiEnvelope,
  PageGraph,
  PageList,
  PageRead,
  PageSummary,
  RecentChangesResponse,
  SiteInfo,
  TranslationLink,
  WikiGraph,
} from '@/api/client';
import { STORAGE_KEYS } from '@/config';
import { AuthProvider } from '@/features/auth/AuthContext';

import AppShell from './AppShell';

describe('AppShell', () => {
  beforeEach(() => {
    window.history.replaceState(null, '', '/');
    localStorage.clear();
    vi.stubGlobal('fetch', vi.fn(mockWikiFetch));
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it('renders the API-backed reader shell and searches pages', async () => {
    render(
      <AuthProvider>
        <AppShell />
      </AuthProvider>,
    );

    expect(screen.getByTestId('site-shell')).not.toHaveClass('has-meta');
    expect(screen.getByRole('navigation', { name: 'Navigation' })).toBeInTheDocument();
    expect(screen.getByRole('navigation', { name: 'Page list' })).toBeInTheDocument();
    expect(screen.getByTestId('reader-panel')).toBeInTheDocument();
    expect(screen.queryByTestId('network-panel')).not.toBeInTheDocument();

    const globalBar = screen.getByRole('banner');
    expect(within(globalBar).getByRole('link', { name: 'BLACK HORIZON 1908' })).toBeInTheDocument();
    expect(within(globalBar).getByRole('searchbox', { name: 'Search' })).toBeInTheDocument();

    expect(await screen.findAllByRole('heading', { name: 'Аккардион', level: 1 })).toHaveLength(2);
    expect(screen.getByTestId('fact-grid')).toHaveTextContent('Столица');
    expect(screen.getByRole('navigation', { name: 'Contents' })).toBeInTheDocument();

    fireEvent.change(within(globalBar).getByRole('searchbox', { name: 'Search' }), {
      target: { value: 'вир' },
    });

    await waitFor(() => {
      expect(fetch).toHaveBeenCalledWith(
        expect.stringContaining('/api/v1/wiki/en/search?'),
        expect.any(Object),
      );
    });

    const nav = screen.getByRole('navigation', { name: 'Page list' });
    expect(within(nav).queryByRole('searchbox')).not.toBeInTheDocument();
    fireEvent.click(await within(nav).findByRole('link', { name: /Виренор/ }));

    expect(await screen.findAllByRole('heading', { name: 'Виренор', level: 1 })).toHaveLength(1);

    const rail = screen.getByRole('navigation', { name: 'Navigation' });
    const graphToggle = within(rail).getByRole('button', { name: /Relations/ });
    await waitFor(() => expect(graphToggle).toHaveTextContent('Relations 1/1'));
    expect(graphToggle).toHaveAttribute('aria-pressed', 'false');

    fireEvent.click(graphToggle);

    expect(graphToggle).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByTestId('site-shell')).toHaveClass('has-meta');
    expect(await screen.findByTestId('network-panel')).toBeInTheDocument();
  });

  it('uses main_page_slug from /site as homeSlug on initial load at /', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn((input: Parameters<typeof fetch>[0]) => {
        const url = requestURL(input);

        if (url === '/api/v1/wiki/site') {
          return jsonResponse<SiteInfo>({ main_page_slug: 'Виренор', site_title: 'Test Wiki' });
        }

        return mockWikiFetch(input);
      }),
    );

    render(
      <AuthProvider>
        <AppShell />
      </AuthProvider>,
    );

    expect(await screen.findAllByRole('heading', { name: 'Виренор', level: 1 })).toHaveLength(2);
  });

  it('clears auth and shows login when propose returns 401', async () => {
    // Seed a stored session so the user appears logged in after validation.
    localStorage.setItem(STORAGE_KEYS.authToken, 'valid-jwt');
    localStorage.setItem(
      STORAGE_KEYS.authAccount,
      JSON.stringify({ id: 'u1', email: 'user@example.com', role_id: 'contributor' }),
    );

    vi.stubGlobal(
      'fetch',
      vi.fn((input: Parameters<typeof fetch>[0]) => {
        const url = requestURL(input);

        if (url === '/api/v1/auth/me') {
          // Token validates OK so the user is shown as logged in.
          return Promise.resolve(
            new Response(
              JSON.stringify({
                ok: true,
                data: { id: 'u1', email: 'user@example.com', role_id: 'contributor', scopes: [] },
              }),
              { status: 200, headers: { 'Content-Type': 'application/json' } },
            ),
          );
        }

        if (url === '/api/v1/wiki/proposals') {
          // Simulate expired token on the proposal endpoint.
          return Promise.resolve(
            new Response(
              JSON.stringify({ ok: false, error: { message: 'invalid or expired token' } }),
              { status: 401, headers: { 'Content-Type': 'application/json' } },
            ),
          );
        }

        return mockWikiFetch(input);
      }),
    );

    window.history.replaceState(null, '', '/propose');

    render(
      <AuthProvider>
        <AppShell />
      </AuthProvider>,
    );

    // Wait for token validation to complete — user email should appear in the global bar.
    await waitFor(() => {
      expect(screen.getByText('user@example.com')).toBeInTheDocument();
    });

    // Fill in and submit the proposal form.
    fireEvent.change(screen.getByRole('textbox', { name: 'Title' }), {
      target: { value: 'Test Page' },
    });
    fireEvent.change(screen.getByRole('textbox', { name: 'Markdown' }), {
      target: { value: '# Test' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Submit proposal' }));

    // After the 401, auth should be cleared → session expired error shown, storage cleared.
    await waitFor(() => {
      expect(screen.getByText('Session expired. Log in again.')).toBeInTheDocument();
    });

    expect(localStorage.getItem(STORAGE_KEYS.authToken)).toBeNull();
  });

  it('renders the map view at /map and resolves the map route', async () => {
    window.history.replaceState(null, '', '/map');

    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({
      clearRect: vi.fn(),
      beginPath: vi.fn(),
      moveTo: vi.fn(),
      lineTo: vi.fn(),
      stroke: vi.fn(),
      arc: vi.fn(),
      fill: vi.fn(),
      fillText: vi.fn(),
      setLineDash: vi.fn(),
      save: vi.fn(),
      restore: vi.fn(),
      translate: vi.fn(),
      scale: vi.fn(),
      strokeStyle: '',
      fillStyle: '',
      globalAlpha: 1,
      lineWidth: 1,
      font: '',
    } as unknown as CanvasRenderingContext2D);

    render(
      <AuthProvider>
        <AppShell />
      </AuthProvider>,
    );

    expect(await screen.findByRole('heading', { name: 'World map', level: 1 })).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByTestId('site-map-canvas')).toBeInTheDocument();
    });
  });

  it('shows create-page CTA when page returns 404, not a generic error', async () => {
    window.history.replaceState(null, '', '/ru/pages/belaur');

    vi.stubGlobal(
      'fetch',
      vi.fn((input: Parameters<typeof fetch>[0]) => {
        return mock404ForSlug('belaur')(input);
      }),
    );

    render(
      <AuthProvider>
        <AppShell />
      </AuthProvider>,
    );

    expect(await screen.findByTestId('missing-page-cta')).toBeInTheDocument();
    expect(screen.queryByText(/Could not load page/)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Propose this page' })).toBeInTheDocument();
  });

  it('routes anonymous user to login when clicking the create-page CTA', async () => {
    window.history.replaceState(null, '', '/ru/pages/belaur');

    vi.stubGlobal(
      'fetch',
      vi.fn((input: Parameters<typeof fetch>[0]) => {
        return mock404ForSlug('belaur')(input);
      }),
    );

    render(
      <AuthProvider>
        <AppShell />
      </AuthProvider>,
    );

    fireEvent.click(await screen.findByRole('button', { name: 'Propose this page' }));

    await waitFor(() => {
      expect(window.location.pathname).toBe('/login');
    });
    expect(screen.queryByTestId('missing-page-cta')).not.toBeInTheDocument();
  });

  it('routes authenticated user to newProposal with slug when clicking the create-page CTA', async () => {
    localStorage.setItem(STORAGE_KEYS.authToken, 'valid-jwt');
    localStorage.setItem(
      STORAGE_KEYS.authAccount,
      JSON.stringify({ id: 'u1', email: 'user@example.com', role_id: 'contributor' }),
    );
    window.history.replaceState(null, '', '/ru/pages/belaur');

    vi.stubGlobal(
      'fetch',
      vi.fn((input: Parameters<typeof fetch>[0]) => {
        const url = requestURL(input);

        if (url === '/api/v1/auth/me') {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                ok: true,
                data: { id: 'u1', email: 'user@example.com', role_id: 'contributor', scopes: [] },
              }),
              { status: 200, headers: { 'Content-Type': 'application/json' } },
            ),
          );
        }

        return mock404ForSlug('belaur')(input);
      }),
    );

    render(
      <AuthProvider>
        <AppShell />
      </AuthProvider>,
    );

    await waitFor(() => {
      expect(screen.getByText('user@example.com')).toBeInTheDocument();
    });

    fireEvent.click(await screen.findByRole('button', { name: 'Propose this page' }));

    await waitFor(() => {
      expect(window.location.pathname).toBe('/propose');
      expect(window.location.search).toContain('slug=belaur');
    });
  });

  it('sidebar loads recent items via getRecentChanges and does not bulk-fetch all pages on init', async () => {
    render(
      <AuthProvider>
        <AppShell />
      </AuthProvider>,
    );

    const sidebarNav = screen.getByRole('navigation', { name: 'Page list' });

    // Recent items from getRecentChanges appear in the sidebar nav
    expect(await within(sidebarNav).findByRole('link', { name: /Виренор/ })).toBeInTheDocument();
    expect(within(sidebarNav).getByRole('link', { name: /Аккардион/ })).toBeInTheDocument();

    // Item count is bounded (mock returns 2, well within the N limit)
    expect(within(sidebarNav).getAllByRole('link').length).toBeLessThanOrEqual(10);

    // "All pages" link is present in the sidebar meta, NOT inside the page-list nav
    expect(within(sidebarNav).queryByRole('link', { name: 'All pages' })).not.toBeInTheDocument();
    // Both the nav-rail and the sidebar-meta carry an "All pages" link
    expect(screen.getAllByRole('link', { name: 'All pages' })).toHaveLength(2);

    // No bulk listPages call was made for the sidebar
    const fetchCalls = (fetch as ReturnType<typeof vi.fn>).mock.calls.map((call: unknown[]) =>
      requestURL(call[0] as Parameters<typeof fetch>[0]),
    );
    const pageListCalls = fetchCalls.filter((url) =>
      /^\/api\/v1\/wiki\/[a-z]{2}\/pages\?/.test(url),
    );
    expect(pageListCalls).toHaveLength(0);
  });

  it('switches to existing translation slug when language is changed on a reader page', async () => {
    window.history.replaceState(null, '', '/en/pages/Аккардион');

    vi.stubGlobal(
      'fetch',
      vi.fn((input: Parameters<typeof fetch>[0]) => {
        const url = requestURL(input);

        if (url.match(/^\/api\/v1\/wiki\/en\/pages\/[^/]+$/)) {
          const translations: TranslationLink[] = [
            { language: 'ru', page_id: 'p-ru', slug: 'Главная', title: 'Главная' },
          ];
          return jsonResponse<PageRead>({ ...pageRead('Аккардион'), translations });
        }

        return mockWikiFetch(input);
      }),
    );

    render(
      <AuthProvider>
        <AppShell />
      </AuthProvider>,
    );

    await screen.findAllByRole('heading', { name: 'Аккардион', level: 1 });

    const switcher = screen.getByRole('combobox', { name: 'UI language' });
    fireEvent.change(switcher, { target: { value: 'ru' } });

    await waitFor(() => {
      expect(decodeURIComponent(window.location.pathname)).toBe('/ru/pages/Главная');
    });
  });

  it('opens newProposal with translation metadata when no ru translation exists but page has translation_group', async () => {
    window.history.replaceState(null, '', '/en/pages/Аккардион');

    vi.stubGlobal(
      'fetch',
      vi.fn((input: Parameters<typeof fetch>[0]) => {
        const url = requestURL(input);

        if (url.match(/^\/api\/v1\/wiki\/en\/pages\/[^/]+$/)) {
          return jsonResponse<PageRead>({
            ...pageRead('Аккардион'),
            translation_group: 'main-group',
            translations: [],
          });
        }

        return mockWikiFetch(input);
      }),
    );

    render(
      <AuthProvider>
        <AppShell />
      </AuthProvider>,
    );

    await screen.findAllByRole('heading', { name: 'Аккардион', level: 1 });

    const switcher = screen.getByRole('combobox', { name: 'UI language' });
    fireEvent.change(switcher, { target: { value: 'ru' } });

    await waitFor(() => {
      expect(window.location.pathname).toBe('/propose');
      expect(decodeURIComponent(window.location.search)).toContain('title=Аккардион');
    });
  });

  it("navigates to that language's main page when no translation exists on the current page", async () => {
    window.history.replaceState(null, '', '/en/pages/Аккардион');

    vi.stubGlobal(
      'fetch',
      vi.fn((input: Parameters<typeof fetch>[0]) => {
        const url = requestURL(input);

        if (url === '/api/v1/wiki/site') {
          return jsonResponse<SiteInfo>({
            main_page_slug: 'Аккардион',
            main_pages: { en: 'Аккардион', ru: 'Главная' },
            site_title: 'Test Wiki',
          });
        }

        return mockWikiFetch(input);
      }),
    );

    render(
      <AuthProvider>
        <AppShell />
      </AuthProvider>,
    );

    await screen.findAllByRole('heading', { name: 'Аккардион', level: 1 });

    const switcher = screen.getByRole('combobox', { name: 'UI language' });
    fireEvent.change(switcher, { target: { value: 'ru' } });

    await waitFor(() => {
      expect(decodeURIComponent(window.location.pathname)).toBe('/ru/pages/Главная');
    });
  });

  it('renders the all pages, categories, and recent changes routes', async () => {
    window.history.replaceState(null, '', '/pages');

    render(
      <AuthProvider>
        <AppShell />
      </AuthProvider>,
    );

    expect(await screen.findByRole('heading', { name: 'All pages', level: 1 })).toBeInTheDocument();

    await waitFor(() => {
      const allPageLinks = within(screen.getByTestId('reader-panel')).getAllByRole('link');
      expect(linkTitles(allPageLinks)).toEqual(['Аккардион', 'Виренор']);
    });

    const rail = screen.getByRole('navigation', { name: 'Navigation' });
    fireEvent.click(within(rail).getByRole('link', { name: 'Categories' }));

    expect(screen.getByRole('heading', { name: 'Categories', level: 1 })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole('link', { name: /Персонажи/ })).toBeInTheDocument();
    });

    fireEvent.click(within(rail).getByRole('link', { name: 'Recent changes' }));

    expect(screen.getByRole('heading', { name: 'Recent changes', level: 1 })).toBeInTheDocument();

    await waitFor(() => {
      const recentLinks = within(screen.getByTestId('reader-panel')).getAllByRole('link');
      expect(linkTitles(recentLinks)).toEqual(['Виренор', 'Аккардион']);
    });
  });
});

function mockWikiFetch(input: Parameters<typeof fetch>[0]): Promise<Response> {
  const url = requestURL(input);

  if (url === '/api/v1/wiki/site') {
    return jsonResponse<SiteInfo>({ main_page_slug: 'Аккардион', site_title: 'Test Wiki' });
  }

  if (url === '/api/v1/wiki/graph') {
    return jsonResponse<WikiGraph>(wikiGraph());
  }

  if (url.match(/^\/api\/v1\/wiki\/[a-z]{2}\/categories$/)) {
    return jsonResponse<{ categories: { name: string; count: number }[] }>({
      categories: [{ name: 'Персонажи', count: 3 }],
    });
  }

  if (url.match(/^\/api\/v1\/wiki\/[a-z]{2}\/categories\//)) {
    return jsonResponse<PageList>({ pages: [] });
  }

  if (url.match(/^\/api\/v1\/wiki\/recent-changes/)) {
    return jsonResponse<RecentChangesResponse>({
      changes: [
        {
          revision_id: 'rev-2',
          page_id: 'page-2',
          slug: 'Виренор',
          title: 'Виренор',
          language: 'ru',
          published_at: '2026-06-21T11:00:00Z',
          published_by: 'mod',
        },
        {
          revision_id: 'rev-1',
          page_id: 'page-1',
          slug: 'Аккардион',
          title: 'Аккардион',
          language: 'ru',
          published_at: '2026-06-20T11:00:00Z',
          published_by: 'mod',
        },
      ],
    });
  }

  if (url.match(/^\/api\/v1\/wiki\/[a-z]{2}\/pages\?/)) {
    return jsonResponse<PageList>({
      pages: [
        pageSummary('page-2', 'Виренор', '2026-06-21T11:00:00Z'),
        pageSummary('page-1', 'Аккардион', '2026-06-20T11:00:00Z'),
      ],
    });
  }

  if (url.match(/^\/api\/v1\/wiki\/[a-z]{2}\/search\?/)) {
    return jsonResponse<PageList>({
      pages: [pageSummary('page-2', 'Виренор')],
    });
  }

  if (url.match(/^\/api\/v1\/wiki\/[a-z]{2}\/pages\/[^/]+\/graph$/)) {
    const slug = decodeURIComponent(
      url.replace(/^\/api\/v1\/wiki\/[a-z]{2}\/pages\//, '').replace('/graph', ''),
    );

    return jsonResponse<PageGraph>(pageGraph(slug));
  }

  if (url.match(/^\/api\/v1\/wiki\/[a-z]{2}\/pages\//)) {
    const slug = decodeURIComponent(url.replace(/^\/api\/v1\/wiki\/[a-z]{2}\/pages\//, ''));

    return jsonResponse<PageRead>(pageRead(slug));
  }

  return Promise.resolve(
    new Response(JSON.stringify({ ok: false, error: { message: 'not found', code: 404 } }), {
      status: 404,
      headers: { 'Content-Type': 'application/json' },
    }),
  );
}

function jsonResponse<T>(data: T): Promise<Response> {
  const envelope: ApiEnvelope<T> = { ok: true, data };

  return Promise.resolve(
    new Response(JSON.stringify(envelope), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }),
  );
}

function requestURL(input: Parameters<typeof fetch>[0]): string {
  if (typeof input === 'string') {
    return input;
  }

  if (input instanceof URL) {
    return input.pathname + input.search;
  }

  return input.url;
}

function linkTitles(links: HTMLElement[]): string[] {
  return links.map((link) => link.querySelector('strong')?.textContent ?? '');
}

function pageSummary(id: string, title: string, updatedAt = '2026-06-20T11:00:00Z'): PageSummary {
  return {
    id,
    slug: title,
    title,
    language: 'ru',
    media_urls: [],
    is_stub: false,
    created_at: '2026-06-20T10:00:00Z',
    updated_at: updatedAt,
  };
}

function pageRead(slug: string): PageRead {
  return {
    ...pageSummary(slug, slug),
    current_revision: `revision-${slug}`,
    html: `<p>${slug} body with <a class="wiki-link" href="#/%D0%92%D0%B8%D1%80%D0%B5%D0%BD%D0%BE%D1%80">Виренор</a>.</p>`,
    markdown: `# ${slug}`,
    infobox: {
      items: [{ key: 'Столица', value: '[[Виренор]]' }],
      cover: { title: slug, kicker: 'BLACK HORIZON 1908' },
    },
    links: [
      {
        target: 'Виренор',
        label: 'Виренор',
        slug: 'Виренор',
        title: 'Виренор',
        resolved: true,
      },
    ],
    headings: [
      { level: 2, id: `${slug}-world`, text: 'Мир' },
      { level: 3, id: `${slug}-history`, text: 'История' },
      { level: 2, id: `${slug}-people`, text: 'Народы' },
    ],
    translations: [],
    published_at: '2026-06-20T12:00:00Z',
  };
}

function pageGraph(slug: string): PageGraph {
  const relatedSlug = slug === 'Виренор' ? 'Аккардион' : 'Виренор';

  return {
    center: graphNode(slug, {
      outbound_count: 1,
      inbound_count: 1,
    }),
    graph: {
      nodes: [
        graphNode(slug, {
          outbound_count: 1,
          inbound_count: 1,
        }),
        graphNode(relatedSlug, {
          inbound_count: 1,
        }),
      ],
      edges: [{ from: slug, to: relatedSlug }],
      adjacency: {
        [slug]: [relatedSlug],
        [relatedSlug]: [],
      },
      backlinks: {
        [slug]: [relatedSlug],
        [relatedSlug]: [slug],
      },
    },
    backlinks: [graphNode(relatedSlug)],
  };
}

function graphNode(
  title: string,
  overrides: Partial<PageGraph['center']> = {},
): PageGraph['center'] {
  return {
    id: title,
    page_id: `page-${title}`,
    slug: title,
    title,
    missing: false,
    stub: false,
    outbound_count: overrides.outbound_count ?? 0,
    inbound_count: overrides.inbound_count ?? 0,
  };
}

function mock404ForSlug(slug: string): (input: Parameters<typeof fetch>[0]) => Promise<Response> {
  const pattern = new RegExp(`/api/v1/wiki/[a-z]{2}/pages/${encodeURIComponent(slug)}(\\?.*)?$`);

  return (input) => {
    const url = requestURL(input);

    if (pattern.test(url)) {
      return Promise.resolve(
        new Response(JSON.stringify({ ok: false, error: { message: 'not found', code: 404 } }), {
          status: 404,
          headers: { 'Content-Type': 'application/json' },
        }),
      );
    }

    return mockWikiFetch(input);
  };
}

function wikiGraph(): WikiGraph {
  return {
    nodes: [
      {
        id: 'n1',
        slug: 'Аккардион',
        title: 'Аккардион',
        missing: false,
        stub: false,
        outbound_count: 1,
        inbound_count: 0,
      },
      {
        id: 'n2',
        slug: 'Виренор',
        title: 'Виренор',
        missing: false,
        stub: false,
        outbound_count: 0,
        inbound_count: 1,
      },
    ],
    edges: [{ from: 'n1', to: 'n2' }],
    adjacency: { n1: ['n2'], n2: [] },
    backlinks: { n1: [], n2: ['n1'] },
  };
}
