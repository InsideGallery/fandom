import { expect, test, type Page } from '@playwright/test';

test('moderator reviews seeded proposals and approves or rejects them', async ({ page }) => {
  const token = 'moderator-token';
  const proposals = [
    proposal({
      id: 'proposal-edit-1',
      kind: 'edit',
      page_id: 'page-1',
      base_revision: 'revision-1',
      proposed_markdown: '# Аккардион\n\nНовая строка.',
      summary: 'Расширил описание',
    }),
    proposal({
      id: 'proposal-new-1',
      kind: 'new',
      proposed_markdown: '# Новая статья\n\nПервый текст.',
      title: 'Новая статья',
      slug: 'novaya-statya',
      summary: 'Добавил новую статью',
    }),
  ];
  let approveAuthorized = false;
  let rejectAuthorized = false;

  await routePublicWiki(page);

  await page.route('/api/v1/auth/login', async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: {
        token,
        account: {
          id: 'moderator-1',
          email: 'moderator@example.com',
          role_id: 'moderator',
        },
      },
    });
  });

  await page.route(
    (url) => url.pathname === '/api/v1/wiki/moderation/proposals',
    async (route) => {
      await route.fulfill({
        contentType: 'application/json',
        json: envelope({ proposals }),
      });
    },
  );

  await page.route(
    (url) => url.pathname.endsWith('/diff'),
    async (route) => {
      const id = proposalIDFromModerationPath(route.request().url(), 'diff');

      await route.fulfill({
        contentType: 'application/json',
        json: envelope(diffFor(id)),
      });
    },
  );

  await page.route(
    (url) => url.pathname.endsWith('/approve'),
    async (route) => {
      approveAuthorized = route.request().headers().authorization === `Bearer ${token}`;
      const id = proposalIDFromModerationPath(route.request().url(), 'approve');
      const approved = proposals.find((item) => item.id === id) ?? proposals[0];

      await route.fulfill({
        contentType: 'application/json',
        json: envelope({
          proposal: {
            ...approved,
            status: 'approved',
            moderator_id: 'moderator-1',
            decided_at: '2026-06-20T13:00:00Z',
          },
          page: pageSummary('page-1', approved.title || 'Аккардион'),
          revision: {
            id: 'revision-approved-1',
            page_id: 'page-1',
            base_revision: approved.base_revision,
            slug: approved.slug || 'Аккардион',
            title: approved.title || 'Аккардион',
            markdown: approved.proposed_markdown,
            rendered_html: '<p>published</p>',
            media_urls: [],
            links: [],
            headings: [],
            infobox: { items: [] },
            published_by: 'moderator-1',
            published_at: '2026-06-20T13:00:00Z',
          },
        }),
      });
    },
  );

  await page.route(
    (url) => url.pathname.endsWith('/reject'),
    async (route) => {
      rejectAuthorized = route.request().headers().authorization === `Bearer ${token}`;
      const id = proposalIDFromModerationPath(route.request().url(), 'reject');
      const rejected = proposals.find((item) => item.id === id) ?? proposals[1];

      await route.fulfill({
        contentType: 'application/json',
        json: envelope({
          ...rejected,
          status: 'rejected',
          moderator_id: 'moderator-1',
          decided_at: '2026-06-20T13:05:00Z',
        }),
      });
    },
  );

  await page.goto('/');
  await page.getByRole('button', { name: 'Войти' }).click();
  await page.getByLabel('Почта').fill('moderator@example.com');
  await page.getByLabel('Пароль').fill('correct horse battery staple');
  await page.locator('.auth-form').getByRole('button', { name: 'Войти' }).click();

  await expect(page.getByText('moderator@example.com')).toBeVisible();
  await page.getByRole('button', { name: 'Модерация' }).click();

  await expect(page).toHaveURL(/\/moderation$/);
  await expect(page.getByRole('heading', { name: 'Очередь предложений' })).toBeVisible();
  await expect(page.getByRole('button', { name: /Расширил описание/ })).toBeVisible();
  await expect(page.getByTestId('proposal-diff')).toContainText('@@ -1,3 +1,3 @@');
  await expect(page.locator('.diff-line.is-insert').first()).toContainText('Новая строка.');

  page.once('dialog', async (dialog) => {
    expect(dialog.message()).toContain('одобрить');
    await dialog.accept();
  });
  await page.getByRole('button', { name: 'Одобрить' }).click();

  await expect(page.getByTestId('decision-outcome')).toContainText('Одобрено');
  await expect(page).toHaveURL(/\/moderation\/proposals\/proposal-new-1$/);
  expect(approveAuthorized).toBe(true);

  await expect(page.getByRole('heading', { name: 'Новая статья' })).toBeVisible();
  await expect(
    page.locator('.diff-line.is-insert').filter({ hasText: 'Первый текст.' }),
  ).toBeVisible();

  page.once('dialog', async (dialog) => {
    expect(dialog.message()).toContain('отклонить');
    await dialog.accept();
  });
  await page.getByRole('button', { name: 'Отклонить' }).click();

  await expect(page.getByTestId('decision-outcome')).toContainText('Отклонено');
  await expect(page.getByText('Нет предложений на модерацию.')).toBeVisible();
  expect(rejectAuthorized).toBe(true);
});

async function routePublicWiki(page: Page) {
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
}

function envelope<T>(data: T) {
  return { ok: true, data };
}

function proposal(input: {
  id: string;
  kind: 'new' | 'edit';
  page_id?: string;
  base_revision?: string;
  proposed_markdown: string;
  summary?: string;
  title?: string;
  slug?: string;
}) {
  return {
    id: input.id,
    kind: input.kind,
    page_id: input.page_id,
    base_revision: input.base_revision,
    proposed_markdown: input.proposed_markdown,
    status: 'pending',
    author_id: 'author-1',
    summary: input.summary,
    title: input.title,
    slug: input.slug,
    created_at: '2026-06-20T12:00:00Z',
    updated_at: '2026-06-20T12:00:00Z',
  };
}

function diffFor(id: string) {
  if (id === 'proposal-new-1') {
    return {
      proposal_id: id,
      kind: 'new',
      hunks: [
        {
          old_start: 0,
          old_lines: 0,
          new_start: 1,
          new_lines: 3,
          lines: [
            { type: 'insert', new_line: 1, content: '# Новая статья' },
            { type: 'insert', new_line: 2, content: '' },
            { type: 'insert', new_line: 3, content: 'Первый текст.' },
          ],
        },
      ],
    };
  }

  return {
    proposal_id: id,
    kind: 'edit',
    page_id: 'page-1',
    base_revision: 'revision-1',
    hunks: [
      {
        old_start: 1,
        old_lines: 3,
        new_start: 1,
        new_lines: 3,
        lines: [
          { type: 'equal', old_line: 1, new_line: 1, content: '# Аккардион' },
          { type: 'equal', old_line: 2, new_line: 2, content: '' },
          { type: 'delete', old_line: 3, content: 'Старый текст.' },
          { type: 'insert', new_line: 3, content: 'Новая строка.' },
        ],
      },
    ],
  };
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
    markdown: `# ${slug}\n\nСтарый текст.`,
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

function proposalIDFromModerationPath(rawURL: string, action: string): string {
  const url = new URL(rawURL);
  const suffix = `/${action}`;

  return decodeURIComponent(url.pathname.slice(0, -suffix.length).split('/').pop() ?? '');
}
