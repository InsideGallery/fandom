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

  it('renders search results without any additional client-side filtering', () => {
    // Caller passes already-filtered pages (server-side search result)
    const pages = [pageSummary('page-2', 'Виренор')];

    render(<PageListSidebar pages={pages} query="вир" onNavigate={vi.fn()} />);

    const nav = screen.getByRole('navigation', { name: 'Page list' });
    expect(linkTitles(nav)).toEqual(['Виренор']);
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
