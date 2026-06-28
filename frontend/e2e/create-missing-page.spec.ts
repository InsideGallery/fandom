import { expect, test } from '@playwright/test';

test('opening a nonexistent slug shows the create-page CTA instead of a generic error', async ({
  page,
}) => {
  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\?/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({ pages: [pageSummary('page-1', 'Аккардион')] }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\/[^/?#]+\/graph$/, async (route) => {
    await route.fulfill({ status: 404, contentType: 'application/json', json: notFound() });
  });

  // Return 404 for the nonexistent page slug.
  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\/belaur(\?.*)?$/, async (route) => {
    await route.fulfill({ status: 404, contentType: 'application/json', json: notFound() });
  });

  await page.goto('/ru/pages/belaur');

  await expect(page.getByTestId('missing-page-cta')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Предложить страницу' })).toBeVisible();
  // Generic error message must not appear.
  await expect(page.getByText(/Не удалось загрузить страницу/)).toHaveCount(0);
});

function envelope<T>(data: T) {
  return { ok: true, data };
}

function notFound() {
  return { ok: false, error: { message: 'not found', code: 404 } };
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
