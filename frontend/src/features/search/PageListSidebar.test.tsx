import { render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import type { PageSummary } from '@/api/client';

import { PageListSidebar } from './PageListSidebar';

describe('PageListSidebar', () => {
  it('sorts pages with Russian collation and filters by the search query', () => {
    const onNavigate = vi.fn();
    const pages = [
      pageSummary('page-3', 'Ярмарка'),
      pageSummary('page-1', 'Аккардион'),
      pageSummary('page-2', 'Виренор'),
    ];

    const { rerender } = render(
      <PageListSidebar
        activeSlug="Аккардион"
        homeSlug="Аккардион"
        pages={pages}
        query=""
        onNavigate={onNavigate}
      />,
    );

    const nav = screen.getByRole('navigation', { name: 'Список страниц' });
    expect(linkTitles(nav)).toEqual(['Аккардион', 'Виренор', 'Ярмарка']);
    expect(screen.queryByRole('searchbox')).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'BLACK HORIZON 1908' })).not.toBeInTheDocument();

    rerender(
      <PageListSidebar
        activeSlug="Аккардион"
        homeSlug="Аккардион"
        pages={pages}
        query="вир"
        onNavigate={onNavigate}
      />,
    );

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
