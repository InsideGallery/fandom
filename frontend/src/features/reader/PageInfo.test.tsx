import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { ApiEnvelope, PageInfo } from '@/api/client';

import { PageInfoView } from './PageInfo';

describe('PageInfoView', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('shows loading state and then renders page metadata', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<PageInfo>(pageInfo())),
    );

    render(<PageInfoView lang="ru" slug="Аккардион" />);

    expect(screen.getByTestId('page-info')).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByTestId('page-info-list')).toBeInTheDocument();
    });

    expect(screen.getByTestId('page-info-list')).toHaveTextContent('3');
    expect(screen.getByTestId('page-info-list')).toHaveTextContent('Иван Петров');
    expect(screen.getByTestId('page-info-list')).toHaveTextContent('Города');
  });

  it('shows inbound and outbound link counts', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<PageInfo>(pageInfo({ inbound_count: 5, outbound_count: 2 }))),
    );

    render(<PageInfoView lang="ru" slug="Аккардион" />);

    await waitFor(() => {
      expect(screen.getByTestId('page-info-list')).toBeInTheDocument();
    });

    expect(screen.getByTestId('page-info-list')).toHaveTextContent('5');
    expect(screen.getByTestId('page-info-list')).toHaveTextContent('2');
  });

  it('calls onBack when the back button is clicked', async () => {
    const onBack = vi.fn();

    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<PageInfo>(pageInfo())),
    );

    render(<PageInfoView lang="ru" slug="Аккардион" onBack={onBack} />);

    await waitFor(() => {
      expect(screen.getByTestId('page-info-list')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /Read/ }));

    expect(onBack).toHaveBeenCalled();
  });

  it('shows error state when fetch fails', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        Promise.resolve(
          new Response(JSON.stringify({ ok: false, error: { message: 'not found', code: 404 } }), {
            status: 404,
            headers: { 'Content-Type': 'application/json' },
          }),
        ),
      ),
    );

    render(<PageInfoView lang="ru" slug="nonexistent" />);

    await waitFor(() => {
      expect(screen.getByText('not found')).toBeInTheDocument();
    });
  });
});

function pageInfo(overrides?: Partial<PageInfo>): PageInfo {
  return {
    id: 'page-1',
    slug: 'Аккардион',
    title: 'Аккардион',
    language: 'ru',
    current_revision: 'rev-3',
    revision_count: 3,
    contributors: [{ id: 'u1', name: 'Иван Петров' }],
    inbound_count: 0,
    outbound_count: 0,
    categories: ['Города'],
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-06-01T00:00:00Z',
    translations: [],
    ...overrides,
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
