import { render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { ApiEnvelope, SiteStats } from '@/api/client';

import { Stats } from './Stats';

describe('Stats', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('shows loading state then renders stat table', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<SiteStats>({
          published_pages: 42,
          stub_pages: 5,
          total_revisions: 130,
          images: 18,
          categories: 7,
          accounts_by_role: { contributor: 10, moderator: 2 },
        }),
      ),
    );

    render(<Stats />);

    expect(screen.getByTestId('site-stats')).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByTestId('stats-table')).toBeInTheDocument();
    });

    expect(screen.getByText('42')).toBeInTheDocument();
    expect(screen.getByText('5')).toBeInTheDocument();
    expect(screen.getByText('130')).toBeInTheDocument();
    expect(screen.getByText('18')).toBeInTheDocument();
    expect(screen.getByText('7')).toBeInTheDocument();
  });

  it('shows accounts by role section when data is present', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<SiteStats>({
          published_pages: 1,
          stub_pages: 0,
          total_revisions: 1,
          images: 0,
          categories: 0,
          accounts_by_role: { contributor: 10, moderator: 2 },
        }),
      ),
    );

    render(<Stats />);

    await waitFor(() => {
      expect(screen.getByTestId('accounts-by-role')).toBeInTheDocument();
    });

    expect(screen.getByText('10')).toBeInTheDocument();
    expect(screen.getByText('contributor')).toBeInTheDocument();
  });

  it('hides accounts section when accounts_by_role is empty', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<SiteStats>({
          published_pages: 0,
          stub_pages: 0,
          total_revisions: 0,
          images: 0,
          categories: 0,
          accounts_by_role: {},
        }),
      ),
    );

    render(<Stats />);

    await waitFor(() => {
      expect(screen.getByTestId('stats-table')).toBeInTheDocument();
    });

    expect(screen.queryByTestId('accounts-by-role')).not.toBeInTheDocument();
  });

  it('shows error message on fetch failure', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.reject(new Error('Network error'))),
    );

    render(<Stats />);

    await waitFor(() => {
      expect(screen.getByText('Network error')).toBeInTheDocument();
    });
  });
});

function jsonResponse<T>(data: T): Promise<Response> {
  const envelope: ApiEnvelope<T> = { ok: true, data };
  return Promise.resolve(
    new Response(JSON.stringify(envelope), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }),
  );
}
