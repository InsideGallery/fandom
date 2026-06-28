import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { ApiEnvelope, RecentChangesResponse } from '@/api/client';

import { RecentChanges } from './RecentChanges';

describe('RecentChanges', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('shows loading state then renders change list', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<RecentChangesResponse>({
          changes: [
            recentChange('rev-1', 'page-1', 'Аккардион', 'ru'),
            recentChange('rev-2', 'page-2', 'Виренор', 'ru'),
          ],
        }),
      ),
    );

    render(<RecentChanges />);

    expect(screen.getByTestId('recent-changes')).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText('Аккардион')).toBeInTheDocument();
      expect(screen.getByText('Виренор')).toBeInTheDocument();
    });
  });

  it('shows empty state when no changes', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<RecentChangesResponse>({ changes: [] })),
    );

    render(<RecentChanges />);

    await waitFor(() => {
      expect(screen.getByText('No changes yet.')).toBeInTheDocument();
    });
  });

  it('shows error message on fetch failure', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.reject(new Error('Network error'))),
    );

    render(<RecentChanges />);

    await waitFor(() => {
      expect(screen.getByText('Network error')).toBeInTheDocument();
    });
  });

  it('displays author name from author field', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<RecentChangesResponse>({
          changes: [
            {
              ...recentChange('rev-1', 'page-1', 'Аккардион', 'ru'),
              author: { id: 'u1', name: 'Иван Петров', email: 'ivan@example.com' },
            },
          ],
        }),
      ),
    );

    render(<RecentChanges />);

    await waitFor(() => {
      expect(screen.getByText('Иван Петров')).toBeInTheDocument();
    });
  });

  it('falls back to published_by when author is absent', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<RecentChangesResponse>({
          changes: [recentChange('rev-1', 'page-1', 'Аккардион', 'ru')],
        }),
      ),
    );

    render(<RecentChanges />);

    await waitFor(() => {
      expect(screen.getByText('moderator')).toBeInTheDocument();
    });
  });

  it('calls onNavigate with slug on page link click', async () => {
    const onNavigate = vi.fn();

    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<RecentChangesResponse>({
          changes: [recentChange('rev-1', 'page-1', 'Аккардион', 'ru')],
        }),
      ),
    );

    render(<RecentChanges onNavigate={onNavigate} />);

    const link = await screen.findByRole('link', { name: /Аккардион/ });
    fireEvent.click(link);

    expect(onNavigate).toHaveBeenCalledWith('аккардион');
  });

  it('shows load-more button when next_before is present', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<RecentChangesResponse>({
          changes: [recentChange('rev-1', 'page-1', 'Аккардион', 'ru')],
          next_before: '2026-06-20T10:00:00Z',
        }),
      ),
    );

    render(<RecentChanges />);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'More' })).toBeInTheDocument();
    });
  });
});

function recentChange(
  revisionId: string,
  pageId: string,
  title: string,
  language: string,
): RecentChangesResponse['changes'][number] {
  return {
    revision_id: revisionId,
    page_id: pageId,
    slug: title.toLowerCase().replace(/\s+/g, '-'),
    title,
    language,
    published_at: '2026-06-20T12:00:00Z',
    published_by: 'moderator',
  };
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
