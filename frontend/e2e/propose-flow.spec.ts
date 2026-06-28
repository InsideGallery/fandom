import { expect, test } from '@playwright/test';

test('logs in, edits a page, uploads media, and submits a pending proposal', async ({ page }) => {
  const token = 'proposal-token';
  let submittedProposal: Record<string, unknown> | null = null;
  let uploadAuthorized = false;

  await page.route(/\/api\/v1\/wiki\/pages\?/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({
        pages: [pageSummary('page-1', 'Аккардион')],
      }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/pages\/[^/?#]+\/graph$/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({
        center: graphNode('Аккардион'),
        graph: {
          nodes: [graphNode('Аккардион')],
          edges: [],
          adjacency: { Аккардион: [] },
          backlinks: { Аккардион: [] },
        },
        backlinks: [],
      }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/pages\/[^/?#]+$/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope(pageRead('Аккардион')),
    });
  });

  await page.route('/api/v1/auth/login', async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: {
        token,
        account: {
          id: 'author-1',
          email: 'author@example.com',
          role_id: 'contributor',
        },
      },
    });
  });

  await page.route('/api/v1/wiki/moderation/media', async (route) => {
    uploadAuthorized = route.request().headers().authorization === `Bearer ${token}`;

    await route.fulfill({
      status: 201,
      contentType: 'application/json',
      json: envelope({
        key: 'media/page-1/uploaded.png',
        url: 'https://cdn.example.test/media/page-1/uploaded.png',
        page_id: 'page-1',
      }),
    });
  });

  await page.route('/api/v1/wiki/proposals', async (route) => {
    submittedProposal = route.request().postDataJSON() as Record<string, unknown>;

    await route.fulfill({
      status: 201,
      contentType: 'application/json',
      json: envelope({
        id: 'proposal-1',
        kind: 'edit',
        page_id: 'page-1',
        base_revision: 'revision-1',
        proposed_markdown: submittedProposal.proposed_markdown,
        status: 'pending',
        author_id: 'author-1',
        summary: submittedProposal.summary,
        created_at: '2026-06-20T12:00:00Z',
        updated_at: '2026-06-20T12:00:00Z',
      }),
    });
  });

  await page.goto('/');
  await page.getByRole('button', { name: 'Войти' }).click();
  await page.getByLabel('Почта').fill('author@example.com');
  await page.getByLabel('Пароль').fill('correct horse battery staple');
  await page.locator('.auth-form').getByRole('button', { name: 'Войти' }).click();

  await expect(page.getByText('author@example.com')).toBeVisible();
  await page.getByRole('navigation', { name: 'Список страниц' }).getByRole('link').click();
  await page.getByRole('button', { name: 'Редактировать' }).click();

  await expect(page).toHaveURL(/\/pages\/%D0%90%D0%BA%D0%BA%D0%B0%D1%80%D0%B4%D0%B8%D0%BE%D0%BD\/edit$/);
  await page.getByLabel('Markdown').fill('# Аккардион\n\nОбновленная версия с [[Виренор]].');

  await page.getByLabel('Загрузить изображение').setInputFiles({
    name: 'symbol.png',
    mimeType: 'image/png',
    buffer: Buffer.from('png'),
  });

  await expect(page.getByLabel('Markdown')).toHaveValue(/uploaded\.png/);
  await page.getByLabel('Краткое описание').fill('Уточнил описание и добавил изображение');
  await page.getByRole('button', { name: 'Отправить предложение' }).click();

  await expect(page.getByTestId('proposal-status')).toContainText('Ожидает модерации');
  await expect(page.getByTestId('pending-summary')).toContainText('1 ожидает модерации');
  expect(uploadAuthorized).toBe(true);
  expect(submittedProposal).toMatchObject({
    kind: 'edit',
    page_id: 'page-1',
    base_revision: 'revision-1',
    summary: 'Уточнил описание и добавил изображение',
  });
  expect(String(submittedProposal?.proposed_markdown)).toContain(
    'https://cdn.example.test/media/page-1/uploaded.png',
  );
});

test('clicking a red (missing) link opens a prefilled proposal form', async ({ page }) => {
  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\?/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({ pages: [pageSummary('page-1', 'Аккардион')] }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\/[^/?#]+\/graph$/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({
        center: graphNode('Аккардион'),
        graph: {
          nodes: [graphNode('Аккардион')],
          edges: [],
          adjacency: { Аккардион: [] },
          backlinks: { Аккардион: [] },
        },
        backlinks: [],
      }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\/[^/?#]+$/, async (route) => {
    const slug = 'Аккардион';
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({
        ...pageSummary('page-1', slug),
        html: '<p>Body text. <a class="missing-link" href="/propose?slug=braur&amp;title=%D0%91%D1%80%D0%B0%D1%83%D1%80">Браур</a>.</p>',
        markdown: `# ${slug}\n\nBody.`,
        infobox: { items: [], cover: { title: slug, kicker: 'BLACK HORIZON 1908' } },
        links: [],
        headings: [],
        published_at: '2026-06-20T12:00:00Z',
      }),
    });
  });

  await page.goto('/ru/');
  await page.getByRole('navigation', { name: 'Список страниц' }).getByRole('link').click();

  await page.locator('.missing-link').click();

  await expect(page).toHaveURL(/\/propose/);
  await expect(page.getByLabel('Название')).toHaveValue('Браур');
  await expect(page.getByLabel('Slug')).toHaveValue('braur');
});

function envelope<T>(data: T) {
  return { ok: true, data };
}

function pageSummary(id: string, title: string) {
  return {
    id,
    slug: title,
    title,
    current_revision: 'revision-1',
    media_urls: [],
    is_stub: false,
    created_at: '2026-06-20T10:00:00Z',
    updated_at: '2026-06-20T11:00:00Z',
  };
}

function pageRead(slug: string) {
  return {
    ...pageSummary('page-1', slug),
    html: `<p>${slug} body.</p>`,
    markdown: `# ${slug}\n\nПервый текст.`,
    infobox: {
      items: [],
      cover: { title: slug, kicker: 'BLACK HORIZON 1908' },
    },
    links: [],
    headings: [],
    published_at: '2026-06-20T12:00:00Z',
  };
}

function graphNode(title: string) {
  return {
    id: title,
    page_id: 'page-1',
    slug: title,
    title,
    missing: false,
    stub: false,
    outbound_count: 0,
    inbound_count: 0,
  };
}
