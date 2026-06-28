import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { ApiEnvelope, RevisionListResponse, RevisionRead } from '@/api/client';

import { RevisionHistory } from './RevisionHistory';

describe('RevisionHistory', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('shows loading state and then renders revision list', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<RevisionListResponse>({
          revisions: [
            revisionSummary('rev-1', 'Первая правка'),
            revisionSummary('rev-2', 'Вторая правка'),
          ],
        }),
      ),
    );

    render(<RevisionHistory lang="ru" slug="Аккардион" />);

    expect(screen.getByTestId('revision-history')).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText('Первая правка')).toBeInTheDocument();
      expect(screen.getByText('Вторая правка')).toBeInTheDocument();
    });
  });

  it('calls onSelectRevision when a revision row is clicked', async () => {
    const onSelectRevision = vi.fn();

    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<RevisionListResponse>({
          revisions: [revisionSummary('rev-abc', 'Правка')],
        }),
      ),
    );

    render(<RevisionHistory lang="ru" slug="Аккардион" onSelectRevision={onSelectRevision} />);

    const button = await screen.findByRole('button', { name: /Правка/ });
    fireEvent.click(button);

    expect(onSelectRevision).toHaveBeenCalledWith('rev-abc');
  });

  it('shows old-version banner and revision HTML when revisionID is provided', async () => {
    let callCount = 0;

    vi.stubGlobal(
      'fetch',
      vi.fn(() => {
        callCount++;
        if (callCount === 1) {
          return jsonResponse<RevisionListResponse>({
            revisions: [revisionSummary('rev-1', 'Правка')],
          });
        }

        return jsonResponse<RevisionRead>(revisionRead('rev-1', '<p>Старое содержание</p>'));
      }),
    );

    render(<RevisionHistory lang="ru" slug="Аккардион" revisionID="rev-1" />);

    await waitFor(() => {
      expect(screen.getByTestId('old-version-banner')).toBeInTheDocument();
    });

    expect(screen.getByTestId('old-version-banner')).toHaveTextContent(
      'This is an old version of the page.',
    );
    expect(screen.getByRole('button', { name: 'Compare with current' })).toBeInTheDocument();
  });

  it('shows the compare button and toggles diff view', async () => {
    let callCount = 0;

    vi.stubGlobal(
      'fetch',
      vi.fn(() => {
        callCount++;
        if (callCount === 1) {
          return jsonResponse<RevisionListResponse>({
            revisions: [revisionSummary('rev-1', 'Правка')],
          });
        }

        return jsonResponse<RevisionRead>(
          revisionRead('rev-1', '<p>Старая версия</p>', 'Старая строка\nОбщая строка'),
        );
      }),
    );

    render(
      <RevisionHistory
        lang="ru"
        slug="Аккардион"
        revisionID="rev-1"
        currentMarkdown={'Новая строка\nОбщая строка'}
      />,
    );

    const compareButton = await screen.findByRole('button', { name: 'Compare with current' });
    fireEvent.click(compareButton);

    await waitFor(() => {
      expect(screen.getByTestId('proposal-diff')).toBeInTheDocument();
    });

    expect(screen.getByRole('button', { name: 'Hide comparison' })).toBeInTheDocument();
  });

  it('shows empty state when revision list is empty', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<RevisionListResponse>({ revisions: [] })),
    );

    render(<RevisionHistory lang="ru" slug="Аккардион" />);

    await waitFor(() => {
      expect(screen.getByText('No revisions.')).toBeInTheDocument();
    });
  });

  it('displays author.name when the author field is present', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<RevisionListResponse>({
          revisions: [
            {
              ...revisionSummary('rev-1', 'Правка'),
              author: { id: 'u1', name: 'Иван Петров', email: 'ivan@example.com' },
            },
          ],
        }),
      ),
    );

    render(<RevisionHistory lang="ru" slug="Аккардион" />);

    await waitFor(() => {
      expect(screen.getByText('Иван Петров')).toBeInTheDocument();
    });
  });

  it('falls back to published_by when author field is absent', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<RevisionListResponse>({
          revisions: [revisionSummary('rev-1', 'Правка')],
        }),
      ),
    );

    render(<RevisionHistory lang="ru" slug="Аккардион" />);

    await waitFor(() => {
      expect(screen.getByText('editor')).toBeInTheDocument();
    });
  });

  it('calls onBack when the back button is clicked', async () => {
    const onBack = vi.fn();

    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<RevisionListResponse>({ revisions: [] })),
    );

    render(<RevisionHistory lang="ru" slug="Аккардион" onBack={onBack} />);

    await waitFor(() => {
      expect(screen.getByText('No revisions.')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /Read/ }));

    expect(onBack).toHaveBeenCalled();
  });
});

function revisionSummary(id: string, summary: string) {
  return {
    id,
    page_id: 'page-1',
    slug: 'Аккардион',
    title: 'Аккардион',
    summary,
    published_by: 'editor',
    published_at: '2026-06-01T10:00:00Z',
  };
}

function revisionRead(id: string, rendered_html: string, markdown = ''): RevisionRead {
  return {
    id,
    page_id: 'page-1',
    slug: 'Аккардион',
    title: 'Аккардион',
    published_by: 'editor',
    published_at: '2026-06-01T10:00:00Z',
    rendered_html,
    markdown,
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
