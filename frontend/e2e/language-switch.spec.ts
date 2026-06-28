import { expect, test } from '@playwright/test';

test('English main page renders and switching UI language to RU navigates to the RU home', async ({
  page,
}) => {
  await page.route(/\/api\/v1\/wiki\/site$/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({
        main_page_slug: 'Аккардион',
        main_pages: { en: 'Аккардион', ru: 'Главная' },
        site_title: 'Test Wiki',
      }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/recent-changes/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({ changes: [] }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\/[^/?#]+\/graph$/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope(emptyGraph()),
    });
  });

  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\/[^/?#]+$/, async (route) => {
    const url = new URL(route.request().url());
    const slug = decodeURIComponent(url.pathname.split('/').pop() ?? '');

    await route.fulfill({
      contentType: 'application/json',
      json: envelope(pageRead(slug)),
    });
  });

  await page.goto('/');

  // The English main page ('Аккардион') is rendered as the home.
  await expect(page.getByRole('heading', { name: 'Аккардион' }).first()).toBeVisible();

  // Switch the language to Russian via the language switcher.
  await page.getByRole('combobox', { name: 'UI language' }).selectOption('ru');

  // The SPA navigates to the Russian main page slug.
  await expect(page).toHaveURL(/\/ru\/(pages\/)?/);
  await expect(page.getByRole('heading', { name: 'Главная' }).first()).toBeVisible();
});

function envelope<T>(data: T) {
  return { ok: true, data };
}

function pageRead(slug: string) {
  return {
    id: `page-${slug}`,
    slug,
    title: slug,
    language: 'ru',
    media_urls: [],
    is_stub: false,
    created_at: '2026-06-20T10:00:00Z',
    updated_at: '2026-06-20T11:00:00Z',
    current_revision: `rev-${slug}`,
    html: `<p>${slug} content.</p>`,
    markdown: `# ${slug}`,
    infobox: {
      items: [],
      cover: { title: slug, kicker: 'BLACK HORIZON 1908' },
    },
    links: [],
    headings: [],
    translations: [],
    published_at: '2026-06-20T12:00:00Z',
  };
}

function emptyGraph() {
  return {
    center: {
      id: 'n1',
      page_id: 'p1',
      slug: 'stub',
      title: 'stub',
      missing: false,
      stub: false,
      outbound_count: 0,
      inbound_count: 0,
    },
    graph: { nodes: [], edges: [], adjacency: {}, backlinks: {} },
    backlinks: [],
  };
}
