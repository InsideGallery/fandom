export type Route =
  | { kind: 'reader'; slug: string | null; lang: string }
  | { kind: 'allPages' }
  | { kind: 'all'; lang: string; prefix?: string }
  | { kind: 'categories' }
  | { kind: 'category'; name: string }
  | { kind: 'recentChanges' }
  | { kind: 'reports' }
  | { kind: 'login' }
  | { kind: 'register' }
  | { kind: 'changePassword' }
  | { kind: 'map' }
  | {
      kind: 'newProposal';
      slug?: string;
      title?: string;
      language?: string;
      translationGroup?: string;
    }
  | { kind: 'editProposal'; slug: string; lang: string }
  | { kind: 'history'; slug: string; lang: string; revisionID?: string }
  | { kind: 'pageInfo'; slug: string; lang: string }
  | { kind: 'moderation'; proposalID: string | null }
  | { kind: 'auditLog' }
  | { kind: 'stats' }
  | { kind: 'watchedPages' };

// English is the base content language (ADR-0003): an unprefixed URL resolves to /en/.
export const defaultLang = 'en';

type RouteTableEntry = {
  kind: Route['kind'];
  match(pathname: string): Route | null;
  build(route: Route): string | null;
};

export const routeTable: RouteTableEntry[] = [
  {
    kind: 'login',
    match: (p) => (p === '/login' ? { kind: 'login' } : null),
    build: (r) => (r.kind === 'login' ? '/login' : null),
  },
  {
    kind: 'register',
    match: (p) => (p === '/register' ? { kind: 'register' } : null),
    build: (r) => (r.kind === 'register' ? '/register' : null),
  },
  {
    kind: 'changePassword',
    match: (p) => (p === '/account/password' ? { kind: 'changePassword' } : null),
    build: (r) => (r.kind === 'changePassword' ? '/account/password' : null),
  },
  {
    kind: 'allPages',
    match: (p) => (p === '/pages' ? { kind: 'allPages' } : null),
    build: (r) => (r.kind === 'allPages' ? '/pages' : null),
  },
  {
    kind: 'all',
    match: (p) => {
      const m = p.match(/^\/([a-z]{2})\/all$/);
      return m?.[1] != null ? { kind: 'all', lang: m[1] } : null;
    },
    build: (r) => {
      if (r.kind !== 'all') return null;
      const base = `/${r.lang}/all`;
      return r.prefix ? `${base}?prefix=${encodeURIComponent(r.prefix)}` : base;
    },
  },
  {
    kind: 'categories',
    match: (p) => (p === '/categories' ? { kind: 'categories' } : null),
    build: (r) => (r.kind === 'categories' ? '/categories' : null),
  },
  {
    kind: 'category',
    match: (p) => {
      const m = p.match(/^\/categories\/([^/]+)$/);
      return m?.[1] != null ? { kind: 'category', name: decodeURIComponent(m[1]) } : null;
    },
    build: (r) => (r.kind === 'category' ? `/categories/${encodeURIComponent(r.name)}` : null),
  },
  {
    kind: 'recentChanges',
    match: (p) => (p === '/recent' ? { kind: 'recentChanges' } : null),
    build: (r) => (r.kind === 'recentChanges' ? '/recent' : null),
  },
  {
    kind: 'reports',
    match: (p) => (p === '/reports' ? { kind: 'reports' } : null),
    build: (r) => (r.kind === 'reports' ? '/reports' : null),
  },
  {
    kind: 'stats',
    match: (p) => (p === '/stats' ? { kind: 'stats' } : null),
    build: (r) => (r.kind === 'stats' ? '/stats' : null),
  },
  {
    kind: 'watchedPages',
    match: (p) => (p === '/watchlist' ? { kind: 'watchedPages' } : null),
    build: (r) => (r.kind === 'watchedPages' ? '/watchlist' : null),
  },
  {
    kind: 'auditLog',
    match: (p) => (p === '/moderation/audit' ? { kind: 'auditLog' } : null),
    build: (r) => (r.kind === 'auditLog' ? '/moderation/audit' : null),
  },
  {
    kind: 'map',
    match: (p) => (p === '/map' ? { kind: 'map' } : null),
    build: (r) => (r.kind === 'map' ? '/map' : null),
  },
  {
    kind: 'newProposal',
    match: (p) => (p === '/propose' ? { kind: 'newProposal' } : null),
    build: (r) => {
      if (r.kind !== 'newProposal') return null;
      const params = new URLSearchParams();
      if (r.slug) params.set('slug', r.slug);
      if (r.title) params.set('title', r.title);
      const qs = params.toString();
      return qs ? `/propose?${qs}` : '/propose';
    },
  },
  {
    kind: 'moderation',
    match: (p) => {
      if (p === '/moderation') return { kind: 'moderation', proposalID: null };
      const m = p.match(/^\/moderation\/proposals\/([^/]+)$/);
      return m?.[1] != null ? { kind: 'moderation', proposalID: decodeSlug(m[1]) } : null;
    },
    build: (r) => {
      if (r.kind !== 'moderation') return null;
      return r.proposalID
        ? `/moderation/proposals/${encodeURIComponent(r.proposalID)}`
        : '/moderation';
    },
  },
  {
    kind: 'editProposal',
    match: (p) => {
      const m = p.match(/^\/([a-z]{2})\/pages\/([^/]+)\/edit$/);
      return m?.[1] != null && m?.[2] != null
        ? { kind: 'editProposal', slug: decodeSlug(m[2]), lang: m[1] }
        : null;
    },
    build: (r) =>
      r.kind === 'editProposal' ? `/${r.lang}/pages/${encodeURIComponent(r.slug)}/edit` : null,
  },
  {
    kind: 'pageInfo',
    match: (p) => {
      const m = p.match(/^\/([a-z]{2})\/pages\/([^/]+)\/info$/);
      return m?.[1] != null && m?.[2] != null
        ? { kind: 'pageInfo', slug: decodeSlug(m[2]), lang: m[1] }
        : null;
    },
    build: (r) =>
      r.kind === 'pageInfo' ? `/${r.lang}/pages/${encodeURIComponent(r.slug)}/info` : null,
  },
  {
    kind: 'history',
    match: (p) => {
      const revM = p.match(/^\/([a-z]{2})\/pages\/([^/]+)\/history\/([^/]+)$/);
      if (revM?.[1] != null && revM?.[2] != null && revM?.[3] != null) {
        return {
          kind: 'history',
          slug: decodeSlug(revM[2]),
          lang: revM[1],
          revisionID: decodeSlug(revM[3]),
        };
      }
      const histM = p.match(/^\/([a-z]{2})\/pages\/([^/]+)\/history$/);
      return histM?.[1] != null && histM?.[2] != null
        ? { kind: 'history', slug: decodeSlug(histM[2]), lang: histM[1] }
        : null;
    },
    build: (r) => {
      if (r.kind !== 'history') return null;
      const base = `/${r.lang}/pages/${encodeURIComponent(r.slug)}/history`;
      return r.revisionID ? `${base}/${encodeURIComponent(r.revisionID)}` : base;
    },
  },
  {
    kind: 'reader',
    match: (p) => {
      const pageM = p.match(/^\/([a-z]{2})\/pages\/([^/]+)$/);
      if (pageM?.[1] != null && pageM?.[2] != null) {
        return { kind: 'reader', slug: decodeSlug(pageM[2]), lang: pageM[1] };
      }
      const rootM = p.match(/^\/([a-z]{2})\/?$/);
      return rootM?.[1] != null ? { kind: 'reader', slug: null, lang: rootM[1] } : null;
    },
    build: (r) => {
      if (r.kind !== 'reader') return null;
      if (r.slug === null) return `/${r.lang}/`;
      return `/${r.lang}/pages/${encodeURIComponent(r.slug)}`;
    },
  },
];

export function matchRoute(pathname: string): Route {
  for (const entry of routeTable) {
    const result = entry.match(pathname);
    if (result !== null) return result;
  }
  return { kind: 'reader', slug: null, lang: defaultLang };
}

export function buildPath(route: Route, homeSlug?: string, contentLang?: string): string {
  if (route.kind === 'reader') {
    const lang = contentLang ?? route.lang ?? defaultLang;
    if (route.slug === null || (homeSlug != null && route.slug === homeSlug)) {
      return `/${lang}/`;
    }
    return `/${route.lang}/pages/${encodeURIComponent(route.slug)}`;
  }

  for (const entry of routeTable) {
    const result = entry.build(route);
    if (result !== null) return result;
  }

  return `/${defaultLang}/`;
}

function decodeSlug(value: string): string {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}
