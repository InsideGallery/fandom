import { render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import type { PageSummary } from '@/api/client';

import { PageListSidebar } from './PageListSidebar';

describe('PageListSidebar', () => {
  it('renders pages as provided — no client-side sort or filter', () => {
    const pages = [
      pageSummary('page-3', 'Ярмарка'),
      pageSummary('page-1', 'Аккардион'),
      pageSummary('page-2', 'Виренор'),
    ];

    render(
      <PageListSidebar
        activeSlug="Аккардион"
        homeSlug="Аккардион"
        pages={pages}
        query=""
        onNavigate={vi.fn()}
      />,
    );

    const nav = screen.getByRole('navigation', { name: 'Page list' });
    expect(linkTitles(nav)).toEqual(['Ярмарка', 'Аккардион', 'Виренор']);
  });

  it('shows All-pages link outside the page nav when query is empty', () => {
    render(
      <PageListSidebar
        pages={[pageSummary('p1', 'Аккардион')]}
        query=""
        onAllPages={vi.fn()}
        onNavigate={vi.fn()}
      />,
    );

    const nav = screen.getByRole('navigation', { name: 'Page list' });
    // All-pages link must NOT be inside the page-list nav
    expect(within(nav).queryByRole('link', { name: 'All pages' })).not.toBeInTheDocument();
    // But it must exist somewhere in the sidebar
    expect(screen.getByRole('link', { name: 'All pages' })).toBeInTheDocument();
  });

  it('hides All-pages link while searching', () => {
    render(
      <PageListSidebar
        pages={[pageSummary('p1', 'Виренор')]}
        query="вир"
        onAllPages={vi.fn()}
        onNavigate={vi.fn()}
      />,
    );

    expect(screen.queryByRole('link', { name: 'All pages' })).not.toBeInTheDocument();
  });

  it('shows a page whose title does not contain the query (body-only match from server)', () => {
    // Server matched on page body text; title/slug have nothing to do with the query.
    // The sidebar must render the server result as-is — no client-side title/slug re-filter.
    const pages = [pageSummary('page-body', 'Ярмарка')];

    render(<PageListSidebar pages={pages} query="dragon" onNavigate={vi.fn()} />);

    const nav = screen.getByRole('navigation', { name: 'Page list' });
    expect(linkTitles(nav)).toEqual(['Ярмарка']);
  });

  it('shows no-results state when the server returns an empty list', () => {
    render(<PageListSidebar pages={[]} query="dragon" onNavigate={vi.fn()} />);

    expect(screen.getByText('Nothing found.')).toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Page list' })).toBeInTheDocument();
  });
});

function linkTitles(nav: HTMLElement): string[] {
  return within(nav)
    .getAllByRole('link')
    .map((link) => {
      return link.querySelector('strong')?.textContent ?? '';
    });
}

function pageSummary(id: string, title: string): PageSummary {
  return {
    id,
    slug: title,
    title,
    language: 'ru',
    media_urls: [],
    is_stub: false,
    created_at: '2026-06-20T10:00:00Z',
    updated_at: '2026-06-20T11:00:00Z',
  };
}
