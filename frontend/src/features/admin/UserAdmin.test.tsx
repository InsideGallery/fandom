import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { AccountResponse } from '@/features/auth/api';
import { UserAdmin } from './UserAdmin';

// Module-level reference — vi.mock is hoisted, so the factory closes over this.
let currentAccount: AccountResponse | null = null;

vi.mock('@/features/auth/AuthContext', () => ({
  useAuthContext: () => ({
    isAuthenticated: currentAccount !== null,
    account: currentAccount,
    token: currentAccount ? 'test-token' : null,
    status: 'authenticated',
    logout: vi.fn(),
    onUnauthorized: vi.fn(),
  }),
}));

const superadminAccount: AccountResponse = {
  id: 'sa-1',
  email: 'superadmin@example.com',
  role_id: 'superadmin',
  extra_scopes: [],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

const moderatorAccount: AccountResponse = {
  id: 'mod-1',
  email: 'mod@example.com',
  role_id: 'moderator',
  extra_scopes: [],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

const contribUser: AccountResponse = {
  id: 'u-1',
  email: 'contrib@example.com',
  role_id: 'contributor',
  extra_scopes: [],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

const modUser: AccountResponse = {
  id: 'u-2',
  email: 'mod@example.com',
  role_id: 'moderator',
  extra_scopes: [],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

function listResponse(accounts: AccountResponse[]) {
  return {
    ok: true,
    data: {
      accounts,
      pagination: { page: 1, limit: 25, total: accounts.length },
    },
  };
}

function jsonFetch(body: unknown, status = 200) {
  return () =>
    Promise.resolve(
      new Response(JSON.stringify(body), {
        status,
        headers: { 'Content-Type': 'application/json' },
      }),
    );
}

describe('UserAdmin', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    currentAccount = null;
  });

  it('renders nothing when account is not superadmin', () => {
    currentAccount = moderatorAccount;
    vi.stubGlobal('fetch', vi.fn());

    const { container } = render(<UserAdmin />);
    expect(container.firstChild).toBeNull();
  });

  it('renders user list for superadmin', async () => {
    currentAccount = superadminAccount;

    vi.stubGlobal('fetch', vi.fn(jsonFetch(listResponse([contribUser, modUser]))));

    render(<UserAdmin />);

    await waitFor(() => {
      expect(screen.getByTestId('admin-users-table')).toBeInTheDocument();
    });

    expect(screen.getAllByText('contrib@example.com').length).toBeGreaterThan(0);
    expect(screen.getAllByText('mod@example.com').length).toBeGreaterThan(0);
  });

  it('filter button sends role=moderator query param', async () => {
    currentAccount = superadminAccount;

    const fetchMock = vi.fn(jsonFetch(listResponse([contribUser, modUser])));
    vi.stubGlobal('fetch', fetchMock);

    render(<UserAdmin />);

    await waitFor(() => {
      expect(screen.getByTestId('admin-users-table')).toBeInTheDocument();
    });

    const filterBtn = screen.getByText('Moderators');
    fireEvent.click(filterBtn);

    await waitFor(() => {
      const calls = fetchMock.mock.calls as unknown as [string, RequestInit?][];
      const lastUrl = calls[calls.length - 1][0];
      expect(lastUrl).toContain('role=moderator');
    });
  });

  it('promote button calls PATCH with moderator role', async () => {
    currentAccount = superadminAccount;

    const patchResponse = { ok: true, data: { ...contribUser, role_id: 'moderator' } };
    let callCount = 0;

    const fetchMock = vi.fn(() => {
      callCount++;
      if (callCount === 2) return jsonFetch(patchResponse)();
      return jsonFetch(listResponse([contribUser]))();
    });
    vi.stubGlobal('fetch', fetchMock);

    render(<UserAdmin />);

    await waitFor(() => {
      expect(screen.getByTestId('admin-users-role-toggle')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByTestId('admin-users-role-toggle'));

    await waitFor(() => {
      const calls = fetchMock.mock.calls as unknown as [string, RequestInit?][];
      const patchCall = calls.find((c) => c[1]?.method === 'PATCH');
      expect(patchCall).toBeDefined();
      const body = JSON.parse(String(patchCall?.[1]?.body)) as { role_id: string };
      expect(body.role_id).toBe('moderator');
    });
  });

  it('demote button calls PATCH with contributor role', async () => {
    currentAccount = superadminAccount;

    const patchResponse = { ok: true, data: { ...modUser, role_id: 'contributor' } };
    let callCount = 0;

    const fetchMock = vi.fn(() => {
      callCount++;
      if (callCount === 2) return jsonFetch(patchResponse)();
      return jsonFetch(listResponse([modUser]))();
    });
    vi.stubGlobal('fetch', fetchMock);

    render(<UserAdmin />);

    await waitFor(() => {
      expect(screen.getByTestId('admin-users-role-toggle')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByTestId('admin-users-role-toggle'));

    await waitFor(() => {
      const calls = fetchMock.mock.calls as unknown as [string, RequestInit?][];
      const patchCall = calls.find((c) => c[1]?.method === 'PATCH');
      expect(patchCall).toBeDefined();
      const body = JSON.parse(String(patchCall?.[1]?.body)) as { role_id: string };
      expect(body.role_id).toBe('contributor');
    });
  });
});
