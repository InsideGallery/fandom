import { expect, test } from '@playwright/test';

test('a freshly registered user can immediately submit a proposal', async ({ page }) => {
  const token = 'contributor-token';
  let submittedProposal: Record<string, unknown> | null = null;

  await page.route(/\/api\/v1\/wiki\/site$/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({ main_page_slug: 'Аккардион', site_title: 'Test Wiki' }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\?/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({ pages: [pageSummary('page-1', 'Аккардион')] }),
    });
  });

  // Registration returns the new account (no token — AuthContext then calls login).
  await page.route('/api/v1/auth/register', async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: {
        account: {
          id: 'new-user-1',
          email: 'newuser@example.com',
          role_id: 'contributor',
        },
      },
    });
  });

  // AuthContext.register() auto-calls login() right after; this issues the JWT.
  await page.route('/api/v1/auth/login', async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: {
        token,
        account: {
          id: 'new-user-1',
          email: 'newuser@example.com',
          role_id: 'contributor',
        },
      },
    });
  });

  await page.route('/api/v1/wiki/proposals', async (route) => {
    submittedProposal = route.request().postDataJSON() as Record<string, unknown>;

    await route.fulfill({
      status: 201,
      contentType: 'application/json',
      json: envelope({
        id: 'proposal-new-1',
        kind: 'new',
        title: submittedProposal.title,
        slug: submittedProposal.slug,
        proposed_markdown: submittedProposal.proposed_markdown,
        status: 'pending',
        author_id: 'new-user-1',
        summary: submittedProposal.summary ?? '',
        created_at: '2026-06-28T12:00:00Z',
        updated_at: '2026-06-28T12:00:00Z',
      }),
    });
  });

  await page.goto('/');

  // Click the Register button in the sidebar auth panel.
  await page.getByRole('button', { name: 'Регистрация' }).click();
  await expect(page).toHaveURL('/register');

  // Fill the registration form.
  await page.getByLabel('Почта').fill('newuser@example.com');
  // Use exact match to distinguish "Пароль" from "Повторите пароль".
  await page.getByLabel('Пароль', { exact: true }).fill('securepassword123');
  await page.getByLabel('Повторите пароль').fill('securepassword123');
  await page.locator('.auth-form').getByRole('button', { name: 'Создать аккаунт' }).click();

  // After register + auto-login, RegisterPage.onSuccess navigates to newProposal.
  await expect(page).toHaveURL('/propose');

  // The contributor is authenticated — the auth-required block must not appear.
  await expect(page.getByText('Нужен вход участника.')).not.toBeVisible();

  // Fill and submit the new-page proposal.
  await page.getByLabel('Название').fill('Тестовая страница');
  await page.getByLabel('Markdown').fill('# Тестовая страница\n\nПервый текст.');
  await page.getByRole('button', { name: 'Отправить предложение' }).click();

  await expect(page.getByTestId('proposal-status')).toContainText('Ожидает модерации');

  expect(submittedProposal).toMatchObject({
    kind: 'new',
    title: 'Тестовая страница',
    proposed_markdown: '# Тестовая страница\n\nПервый текст.',
  });
});

test('an anonymous user visiting the proposal form cannot submit', async ({ page }) => {
  await page.route(/\/api\/v1\/wiki\/site$/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({ main_page_slug: '', site_title: 'Test Wiki' }),
    });
  });

  await page.route(/\/api\/v1\/wiki\/[a-z]{2}\/pages\?/, async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      json: envelope({ pages: [] }),
    });
  });

  await page.goto('/propose');

  // The auth-required block is shown, prompting login or registration.
  await expect(page.getByText('Нужен вход участника.')).toBeVisible();

  // The submit button is disabled — an anonymous user cannot send a proposal.
  await expect(page.getByRole('button', { name: 'Отправить предложение' })).toBeDisabled();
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
    created_at: '2026-06-28T10:00:00Z',
    updated_at: '2026-06-28T11:00:00Z',
  };
}
