import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { ApiEnvelope } from '@/api/client';

import type { WatchedPagesResponse } from './api';
import { WatchToggle } from './WatchToggle';

vi.mock('@/features/auth/AuthContext', () => ({
  useAuthContext: () => ({
    isAuthenticated: true,
    account: {
      id: 'contributor-1',
      email: 'user@example.com',
      role_id: 'contributor',
      extra_scopes: [],
    },
    token: 'test-token',
    status: 'authenticated',
    logout: vi.fn(),
    onUnauthorized: vi.fn(),
  }),
}));

describe('WatchToggle', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('shows Follow when page is not watched', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => watchListResponse([])),
    );

    render(<WatchToggle pageID="page-1" />);

    await waitFor(() => {
      expect(screen.getByRole('button')).toBeInTheDocument();
    });

    expect(screen.getByRole('button').textContent).toMatch(/follow/i);
  });

  it('shows Unfollow when page is already watched', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => watchListResponse([{ page_id: 'page-1', created_at: '2026-06-28T00:00:00Z' }])),
    );

    render(<WatchToggle pageID="page-1" />);

    await waitFor(() => {
      const btn = screen.getByRole('button');
      expect(btn.getAttribute('aria-pressed')).toBe('true');
    });
  });

  it('calls follow API when Follow is clicked', async () => {
    let callCount = 0;

    vi.stubGlobal(
      'fetch',
      vi.fn((_url: string, init?: RequestInit) => {
        callCount++;

        if ((init?.method ?? 'GET') === 'POST') {
          return jsonResponse<null>(null);
        }

        return watchListResponse([]);
      }),
    );

    render(<WatchToggle pageID="page-2" />);

    await waitFor(() => {
      expect(screen.getByRole('button')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button'));

    await waitFor(() => {
      expect(callCount).toBeGreaterThanOrEqual(2);
    });
  });

  it('calls unfollow API when Unfollow is clicked', async () => {
    let deleteCalled = false;

    vi.stubGlobal(
      'fetch',
      vi.fn((_url: string, init?: RequestInit) => {
        if (init?.method === 'DELETE') {
          deleteCalled = true;

          return jsonResponse<null>(null);
        }

        return watchListResponse([{ page_id: 'page-3', created_at: '2026-06-28T00:00:00Z' }]);
      }),
    );

    render(<WatchToggle pageID="page-3" />);

    await waitFor(() => {
      const btn = screen.getByRole('button');
      expect(btn.getAttribute('aria-pressed')).toBe('true');
    });

    fireEvent.click(screen.getByRole('button'));

    await waitFor(() => {
      expect(deleteCalled).toBe(true);
    });
  });
});

function watchListResponse(watches: WatchedPagesResponse['watches']): Promise<Response> {
  return jsonResponse<WatchedPagesResponse>({ watches });
}

function jsonResponse<T>(data: T): Promise<Response> {
  const envelope: ApiEnvelope<T> = { ok: true, data };

  return Promise.resolve(
    new Response(JSON.stringify(envelope), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }),
  );
}
