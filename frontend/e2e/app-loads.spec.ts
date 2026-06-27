import { expect, test } from '@playwright/test';

test('reads a page and searches the sidebar through the public API', async ({ page }) => {
  let searchRequests = 0;

  await page.route(/\/api\/v1\/wiki\/pages\?/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({
        pages: [pageSummary('page-2', 'Виренор'), pageSummary('page-1', 'Аккардион')],
      }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/search\?/, async (route) => {
    searchRequests += 1;

    await route.fulfill({
      contentType: 'application/json',
      json: envelope({
        pages: [pageSummary('page-2', 'Виренор')],
      }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/pages\/[^/?#]+\/graph$/, async (route) => {
    const url = new URL(route.request().url());
    const slug = decodeURIComponent(url.pathname.split('/').at(-2) ?? '');

    await route.fulfill({
      contentType: 'application/json',
      json: envelope(pageGraph(slug)),
    });
  });

  await page.route(/\/api\/v1\/wiki\/pages\/[^/?#]+$/, async (route) => {
    const url = new URL(route.request().url());
    const slug = decodeURIComponent(url.pathname.split('/').pop() ?? '');

    await route.fulfill({
      contentType: 'application/json',
      json: envelope(pageRead(slug)),
    });
  });

  await page.goto('/');

  await expect(page.getByTestId('site-shell')).toBeVisible();
  await expect(page.getByTestId('reader-panel')).toBeVisible();
  await expect(page.getByTestId('network-panel')).toHaveCount(0);
  await expect(page.getByRole('heading', { name: 'Аккардион' }).first()).toBeVisible();
  await expect(page.getByTestId('fact-grid')).toContainText('Столица');
  await expect(page.locator('.note-body .wiki-link')).toContainText('Виренор');

  await page.getByRole('searchbox').fill('вир');

  const nav = page.getByRole('navigation', { name: 'Список страниц' });
  await expect(nav.getByRole('link', { name: /Виренор/ })).toBeVisible();
  expect(searchRequests).toBeGreaterThan(0);

  await nav.getByRole('link', { name: /Виренор/ }).click();

  await expect(page).toHaveURL(/\/pages\/%D0%92%D0%B8%D1%80%D0%B5%D0%BD%D0%BE%D1%80$/);
  await expect(page.getByRole('heading', { name: 'Виренор' }).first()).toBeVisible();
});

function envelope<T>(data: T) {
  return { ok: true, data };
}

function pageSummary(id: string, title: string) {
  return {
    id,
    slug: title,
    title,
    media_urls: [],
    is_stub: false,
    created_at: '2026-06-20T10:00:00Z',
    updated_at: '2026-06-20T11:00:00Z',
  };
}

function pageRead(slug: string) {
  return {
    ...pageSummary(slug, slug),
    current_revision: `revision-${slug}`,
    html: `<p>${slug} связан с <a class="wiki-link" href="#/%D0%92%D0%B8%D1%80%D0%B5%D0%BD%D0%BE%D1%80">Виренор</a> и <span class="missing-link">Нет страницы</span>.</p>`,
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
    headings: [],
    published_at: '2026-06-20T12:00:00Z',
  };
}

function pageGraph(slug: string) {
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
  overrides: Partial<{ inbound_count: number; outbound_count: number }> = {},
) {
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
