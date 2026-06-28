import { render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { STORAGE_KEYS } from '@/config';

import { AuthProvider, useAuthContext } from './AuthContext';

function AuthStatus() {
  const auth = useAuthContext();
  return (
    <div>
      <span data-testid="status">{auth.status}</span>
      <span data-testid="email">{auth.account?.email ?? ''}</span>
      <span data-testid="authenticated">{String(auth.isAuthenticated)}</span>
    </div>
  );
}

const meOk = {
  id: 'user-1',
  email: 'test@example.com',
  role_id: 'contributor',
  scopes: [],
};

const meEnvelope = { ok: true, data: meOk };

function meResponse(status: number, body: unknown): Promise<Response> {
  return Promise.resolve(
    new Response(JSON.stringify(body), {
      status,
      headers: { 'Content-Type': 'application/json' },
    }),
  );
}

describe('AuthProvider – stored token validation on mount', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it('starts anonymous with no stored token', async () => {
    vi.stubGlobal('fetch', vi.fn());

    render(
      <AuthProvider>
        <AuthStatus />
      </AuthProvider>,
    );

    expect(screen.getByTestId('status')).toHaveTextContent('anonymous');
    expect(screen.getByTestId('authenticated')).toHaveTextContent('false');
    expect(vi.mocked(fetch)).not.toHaveBeenCalled();
  });

  it('validates a stored token: success → authenticated with refreshed account', async () => {
    localStorage.setItem(STORAGE_KEYS.authToken, 'valid-jwt');
    localStorage.setItem(
      STORAGE_KEYS.authAccount,
      JSON.stringify({ id: 'user-1', email: 'old@example.com', role_id: 'reader' }),
    );

    vi.stubGlobal(
      'fetch',
      vi.fn(() => meResponse(200, meEnvelope)),
    );

    render(
      <AuthProvider>
        <AuthStatus />
      </AuthProvider>,
    );

    // During validation the component shows loading state (not authenticated).
    expect(screen.getByTestId('status')).toHaveTextContent('loading');
    expect(screen.getByTestId('authenticated')).toHaveTextContent('false');

    await waitFor(() => {
      expect(screen.getByTestId('status')).toHaveTextContent('authenticated');
    });

    expect(screen.getByTestId('authenticated')).toHaveTextContent('true');
    // Account is refreshed from the me() response.
    expect(screen.getByTestId('email')).toHaveTextContent('test@example.com');

    // Token still in storage, account refreshed.
    expect(localStorage.getItem(STORAGE_KEYS.authToken)).toBe('valid-jwt');
    expect(JSON.parse(localStorage.getItem(STORAGE_KEYS.authAccount) ?? '{}')).toMatchObject({
      email: 'test@example.com',
    });

    expect(vi.mocked(fetch)).toHaveBeenCalledWith(
      expect.stringContaining('/api/v1/auth/me'),
      expect.any(Object),
    );
  });

  it('validates a stored token: 401 → clears auth and storage', async () => {
    localStorage.setItem(STORAGE_KEYS.authToken, 'expired-jwt');
    localStorage.setItem(
      STORAGE_KEYS.authAccount,
      JSON.stringify({ id: 'user-1', email: 'test@example.com', role_id: 'contributor' }),
    );

    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        meResponse(401, { ok: false, error: { message: 'invalid or expired token', code: 401 } }),
      ),
    );

    render(
      <AuthProvider>
        <AuthStatus />
      </AuthProvider>,
    );

    // Starts loading while token is being validated.
    expect(screen.getByTestId('status')).toHaveTextContent('loading');

    await waitFor(() => {
      expect(screen.getByTestId('status')).toHaveTextContent('anonymous');
    });

    expect(screen.getByTestId('authenticated')).toHaveTextContent('false');
    expect(screen.getByTestId('email')).toHaveTextContent('');

    // Storage cleared.
    expect(localStorage.getItem(STORAGE_KEYS.authToken)).toBeNull();
    expect(localStorage.getItem(STORAGE_KEYS.authAccount)).toBeNull();
  });

  it('validates a stored token: network error → clears auth', async () => {
    localStorage.setItem(STORAGE_KEYS.authToken, 'some-jwt');
    localStorage.setItem(
      STORAGE_KEYS.authAccount,
      JSON.stringify({ id: 'user-1', email: 'test@example.com', role_id: 'contributor' }),
    );

    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.reject(new Error('Network error'))),
    );

    render(
      <AuthProvider>
        <AuthStatus />
      </AuthProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId('status')).toHaveTextContent('anonymous');
    });

    expect(localStorage.getItem(STORAGE_KEYS.authToken)).toBeNull();
  });
});
