import { expect, test } from '@playwright/test';

// NOTE: these tests depend on Phase 16 moving the map to /{lang}/map;
// until then the route is /map (flat, no lang prefix).

test('visiting /map shows the canvas and accessible node list', async ({ page }) => {
  await page.route(/\/api\/v1\/wiki\/graph$/, async (route) => {
    await route.fulfill({ contentType: 'application/json', json: envelope(wikiGraph()) });
  });

  await page.route(/\/api\/v1\/wiki\/site$/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({ main_page_slug: 'Аккардион', site_title: 'Test' }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\?/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({ pages: [pageSummary('Аккардион')] }),
    });
  });

  await page.goto('/map');

  await expect(page.getByRole('heading', { name: 'Карта мира', level: 1 })).toBeVisible();
  await expect(page.getByTestId('site-map-canvas')).toBeVisible();
  await expect(page.getByLabel('Ссылки на страницы карты мира')).toBeAttached();
  await expect(page.getByRole('link', { name: 'Аккардион' })).toBeVisible();
});

test('clicking the main-page map preview navigates to /map', async ({ page }) => {
  await page.route(/\/api\/v1\/wiki\/graph$/, async (route) => {
    await route.fulfill({ contentType: 'application/json', json: envelope(wikiGraph()) });
  });

  await page.route(/\/api\/v1\/wiki\/site$/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({ main_page_slug: 'Аккардион', site_title: 'Test' }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\?/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({ pages: [pageSummary('Аккардион')] }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\/[^/?#]+\/graph$/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({
        center: graphNode('Аккардион'),
        graph: { nodes: [], edges: [], adjacency: {}, backlinks: {} },
        backlinks: [],
        relevant: [],
      }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\/[^/?#]+$/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope(pageRead('Аккардион')),
    });
  });

  await page.goto('/ru/');

  await expect(page.getByTestId('map-preview')).toBeVisible();

  await page.getByTestId('map-preview-link').click();

  await expect(page).toHaveURL('/map');
  await expect(page.getByRole('heading', { name: 'Карта мира', level: 1 })).toBeVisible();
});

function envelope<T>(data: T) {
  return { ok: true, data };
}

function wikiGraph() {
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

function pageSummary(title: string) {
  return {
    id: title,
    slug: title,
    title,
    language: 'ru',
    media_urls: [],
    is_stub: false,
    created_at: '2026-06-28T10:00:00Z',
    updated_at: '2026-06-28T11:00:00Z',
  };
}

function pageRead(title: string) {
  return {
    ...pageSummary(title),
    current_revision: `rev-${title}`,
    html: `<p>${title}</p>`,
    markdown: `# ${title}`,
    infobox: { items: [], cover: { title, kicker: 'BLACK HORIZON 1908' } },
    links: [],
    headings: [],
    translations: [],
    published_at: '2026-06-28T12:00:00Z',
  };
}

function graphNode(title: string) {
  return {
    id: title,
    page_id: `page-${title}`,
    slug: title,
    title,
    missing: false,
    stub: false,
    outbound_count: 0,
    inbound_count: 0,
  };
}
