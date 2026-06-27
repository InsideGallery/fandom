import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { ApiEnvelope, PageList, PageSummary } from '@/api/client';

import { CategoryView } from './CategoryView';

describe('CategoryView', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('renders category heading and member pages', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<PageList>({
          pages: [pageItem('p1', 'Город один', 'Город1'), pageItem('p2', 'Город два', 'Город2')],
        }),
      ),
    );

    render(<CategoryView lang="ru" name="Города" onNavigate={vi.fn()} />);

    expect(screen.getByRole('heading', { name: 'Города', level: 1 })).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByRole('link', { name: /Город один/ })).toBeInTheDocument();
      expect(screen.getByRole('link', { name: /Город два/ })).toBeInTheDocument();
    });

    expect(screen.queryByRole('button', { name: 'Ещё' })).not.toBeInTheDocument();
  });

  it('calls onNavigate when a page link is clicked', async () => {
    const onNavigate = vi.fn();
    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<PageList>({ pages: [pageItem('p1', 'Виренор', 'Виренор')] })),
    );

    render(<CategoryView lang="ru" name="Города" onNavigate={onNavigate} />);

    const link = await screen.findByRole('link', { name: /Виренор/ });
    fireEvent.click(link);

    expect(onNavigate).toHaveBeenCalledWith('Виренор');
  });

  it('shows load-more button and appends pages on click', async () => {
    let callCount = 0;
    vi.stubGlobal(
      'fetch',
      vi.fn(() => {
        callCount++;
        if (callCount === 1) {
          return jsonResponse<PageList>({
            pages: [pageItem('p1', 'Город один', 'Город1')],
            next_cursor: 'cursor-abc',
          });
        }
        return jsonResponse<PageList>({ pages: [pageItem('p2', 'Город два', 'Город2')] });
      }),
    );

    render(<CategoryView lang="ru" name="Города" onNavigate={vi.fn()} />);

    const loadMore = await screen.findByRole('button', { name: 'Ещё' });
    fireEvent.click(loadMore);

    await waitFor(() => {
      expect(screen.getByRole('link', { name: /Город один/ })).toBeInTheDocument();
      expect(screen.getByRole('link', { name: /Город два/ })).toBeInTheDocument();
    });

    expect(screen.queryByRole('button', { name: 'Ещё' })).not.toBeInTheDocument();
  });

  it('shows empty state when category has no pages', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<PageList>({ pages: [] })),
    );

    render(<CategoryView lang="ru" name="Пусто" onNavigate={vi.fn()} />);

    await waitFor(() => {
      expect(screen.getByText('В этой категории пока нет страниц.')).toBeInTheDocument();
    });
  });
});

function pageItem(id: string, title: string, slug: string): PageSummary {
  return {
    id,
    slug,
    title,
    language: 'ru',
    media_urls: [],
    is_stub: false,
    created_at: '2026-01-01',
    updated_at: '2026-01-01',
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
