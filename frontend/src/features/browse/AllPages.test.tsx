import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ApiEnvelope, PageList, PageSummary } from '@/api/client';

import { AllPages } from './AllPages';

const makePage = (id: string, slug: string, title: string): PageSummary => ({
  id,
  slug,
  title,
  language: 'ru',
  media_urls: [],
  categories: [],
  is_stub: false,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
});

const mockPages: PageSummary[] = [
  makePage('1', 'akkardion', 'Аккардион'),
  makePage('2', 'azurit', 'Азурит'),
  makePage('3', 'virenor', 'Виренор'),
  makePage('4', 'gorod', 'Город'),
];

function mockFetch(pages: PageSummary[]) {
  const envelope: ApiEnvelope<PageList> = {
    ok: true,
    data: { pages, next_cursor: undefined },
    pagination: { total: pages.length, page: 1, pages: 1, per_page: pages.length },
  };
  vi.stubGlobal(
    'fetch',
    vi.fn(() =>
      Promise.resolve({
        ok: true,
        json: () => Promise.resolve(envelope),
      }),
    ),
  );
}

describe('AllPages', () => {
  beforeEach(() => {
    vi.unstubAllGlobals();
  });

  it('groups pages by first letter of title', async () => {
    mockFetch(mockPages);

    render(<AllPages lang="ru" onNavigate={() => undefined} onSelectPrefix={() => undefined} />);

    await waitFor(() => {
      expect(screen.queryByText('Loading pages.')).not.toBeInTheDocument();
    });

    // Should have letter group headings А and В and Г
    expect(screen.getByRole('heading', { name: 'А', level: 2 })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'В', level: 2 })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Г', level: 2 })).toBeInTheDocument();

    // Both А-pages should be in the А group
    expect(screen.getByRole('link', { name: /Аккардион/i })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Азурит/i })).toBeInTheDocument();
  });

  it('navigates to the page when a link is clicked', async () => {
    mockFetch([makePage('1', 'akkardion', 'Аккардион')]);
    const onNavigate = vi.fn();

    render(<AllPages lang="ru" onNavigate={onNavigate} onSelectPrefix={() => undefined} />);

    await waitFor(() => {
      expect(screen.queryByText('Loading pages.')).not.toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('link', { name: /Аккардион/i }));
    expect(onNavigate).toHaveBeenCalledWith('akkardion');
  });

  it('calls onSelectPrefix when a letter button is clicked', async () => {
    mockFetch(mockPages);
    const onSelectPrefix = vi.fn();

    render(<AllPages lang="ru" onNavigate={() => undefined} onSelectPrefix={onSelectPrefix} />);

    await waitFor(() => {
      expect(screen.queryByText('Loading pages.')).not.toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: 'А' }));
    expect(onSelectPrefix).toHaveBeenCalledWith('А');
  });

  it('shows empty state when no pages returned', async () => {
    mockFetch([]);

    render(<AllPages lang="ru" onNavigate={() => undefined} onSelectPrefix={() => undefined} />);

    await waitFor(() => {
      expect(screen.queryByText('Loading pages.')).not.toBeInTheDocument();
    });

    expect(screen.getByText('No published pages yet.')).toBeInTheDocument();
  });

  it('shows error when fetch fails', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        Promise.resolve({
          ok: false,
          status: 500,
          json: () => Promise.resolve({ ok: false, error: { message: 'server error', code: 500 } }),
        }),
      ),
    );

    render(<AllPages lang="ru" onNavigate={() => undefined} onSelectPrefix={() => undefined} />);

    await waitFor(() => {
      expect(screen.queryByText('Loading pages.')).not.toBeInTheDocument();
    });

    expect(screen.getByText('server error')).toBeInTheDocument();
  });
});
