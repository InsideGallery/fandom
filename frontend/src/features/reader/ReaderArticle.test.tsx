import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import type { GraphNode, PageRead } from '@/api/client';

import { ReaderArticle } from './ReaderArticle';

describe('ReaderArticle', () => {
  it('renders the cover, fact grid, sanitized API HTML, and wiki-link navigation', () => {
    const onNavigate = vi.fn();

    render(
      <ReaderArticle
        fallbackCoverImage="/fallback-cover.png"
        homeSlug="Аккардион"
        page={pageRead()}
        onNavigate={onNavigate}
      />,
    );

    expect(screen.getByLabelText('BLACK HORIZON 1908')).toBeInTheDocument();
    expect(screen.getByTestId('fact-grid')).toHaveTextContent('Столица');
    expect(screen.getByTestId('fact-grid')).toHaveTextContent('Виренор');
    expect(screen.getByTestId('reader-article')).toHaveTextContent(
      'Город связан с Виренор и Нет страницы.',
    );
    expect(screen.getByText('Нет страницы')).toHaveClass('missing-link');

    const bodyWikiLink = screen
      .getByTestId('reader-article')
      .querySelector('.note-body .wiki-link');
    expect(bodyWikiLink).toBeInstanceOf(HTMLElement);

    fireEvent.click(bodyWikiLink as HTMLElement);

    expect(onNavigate).toHaveBeenCalledWith('Виренор');
  });

  it('renders article tabs and calls edit/history handlers', () => {
    const page = pageRead();
    const onEdit = vi.fn();
    const onHistory = vi.fn();

    render(
      <ReaderArticle
        fallbackCoverImage="/fallback-cover.png"
        homeSlug="Аккардион"
        page={page}
        onEdit={onEdit}
        onHistory={onHistory}
      />,
    );

    expect(screen.getByRole('button', { name: 'Читать' })).toHaveClass('is-active');
    fireEvent.click(screen.getByRole('button', { name: 'Править' }));
    fireEvent.click(screen.getByRole('button', { name: 'История' }));

    expect(onEdit).toHaveBeenCalledWith(page);
    expect(onHistory).toHaveBeenCalledWith(page);
    expect(screen.queryByRole('button', { name: 'Редактировать' })).not.toBeInTheDocument();
  });

  it('renders category links and hides the footer when the page has no categories', () => {
    const onNavigateCategory = vi.fn();
    const { rerender } = render(
      <ReaderArticle
        fallbackCoverImage="/fallback-cover.png"
        homeSlug="Аккардион"
        page={pageRead({ categories: ['Города', 'Лор'] })}
        onNavigateCategory={onNavigateCategory}
      />,
    );

    const footer = screen.getByText('Категории:').closest('footer');
    expect(footer).toHaveClass('page-categories');
    fireEvent.click(screen.getByRole('link', { name: 'Города' }));

    expect(onNavigateCategory).toHaveBeenCalledWith('Города');

    rerender(
      <ReaderArticle
        fallbackCoverImage="/fallback-cover.png"
        homeSlug="Аккардион"
        page={pageRead({ categories: [] })}
        onNavigateCategory={onNavigateCategory}
      />,
    );

    expect(screen.queryByText('Категории:')).not.toBeInTheDocument();
  });

  it('shows the cover only for the home page by default', () => {
    const { container, rerender } = render(
      <ReaderArticle
        fallbackCoverImage="/fallback-cover.png"
        homeSlug="Аккардион"
        page={pageRead()}
      />,
    );

    expect(container.querySelector('.cover')).toBeInTheDocument();

    rerender(
      <ReaderArticle
        fallbackCoverImage="/fallback-cover.png"
        homeSlug="Аккардион"
        page={pageRead({ slug: 'Виренор', title: 'Виренор' })}
      />,
    );

    expect(container.querySelector('.cover')).not.toBeInTheDocument();
  });

  it('renders relevant links table with relation markers and navigates', () => {
    const onNavigate = vi.fn();
    const башня = graphNode('Башня');
    const архив = graphNode('Архив');

    render(
      <ReaderArticle
        backlinks={[башня]}
        fallbackCoverImage="/fallback-cover.png"
        homeSlug="Аккардион"
        outboundIds={['Башня', 'Архив']}
        page={pageRead()}
        relevant={[башня, архив]}
        onNavigate={onNavigate}
      />,
    );

    const section = screen.getByRole('region', { name: 'Связанные страницы' });
    expect(section).toBeInTheDocument();
    expect(section).toHaveTextContent('Башня');
    expect(section).toHaveTextContent('Архив');

    // Башня is in backlinks AND outboundIds → mutual ↔
    const rows = section.querySelectorAll('tbody tr');
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent('↔');
    // Архив is outbound-only (not in backlinks) → →
    expect(rows[1]).toHaveTextContent('→');

    fireEvent.click(screen.getByRole('link', { name: 'Башня' }));
    expect(onNavigate).toHaveBeenCalledWith('Башня');
  });

  it('hides the relevant links table when relevant list is empty', () => {
    render(
      <ReaderArticle
        fallbackCoverImage="/fallback-cover.png"
        homeSlug="Аккардион"
        page={pageRead()}
        relevant={[]}
      />,
    );

    expect(screen.queryByRole('region', { name: 'Связанные страницы' })).not.toBeInTheDocument();
  });

  it('shows inbound-only marker for backlink not in outbound', () => {
    const архив = graphNode('Архив');

    render(
      <ReaderArticle
        backlinks={[архив]}
        fallbackCoverImage="/fallback-cover.png"
        homeSlug="Аккардион"
        outboundIds={[]}
        page={pageRead()}
        relevant={[архив]}
        onNavigate={vi.fn()}
      />,
    );

    const rows = screen
      .getByRole('region', { name: 'Связанные страницы' })
      .querySelectorAll('tbody tr');
    expect(rows[0]).toHaveTextContent('←');
  });

  it('renders redirect banner when page has redirected_from and calls onNavigateNoRedirect', () => {
    const onNavigateNoRedirect = vi.fn();

    render(
      <ReaderArticle
        fallbackCoverImage="/fallback-cover.png"
        homeSlug="Аккардион"
        page={pageRead({ redirected_from: 'СтарыйСлаг' })}
        onNavigateNoRedirect={onNavigateNoRedirect}
      />,
    );

    const banner = screen.getByRole('note');
    expect(banner).toHaveClass('redirect-banner');
    expect(banner).toHaveTextContent('Перенаправлено с');
    expect(banner).toHaveTextContent('СтарыйСлаг');

    fireEvent.click(screen.getByRole('link', { name: 'СтарыйСлаг' }));

    expect(onNavigateNoRedirect).toHaveBeenCalledWith('СтарыйСлаг');
  });

  it('renders loop banner when page has redirect_loop', () => {
    render(
      <ReaderArticle
        fallbackCoverImage="/fallback-cover.png"
        homeSlug="Аккардион"
        page={pageRead({ redirect_loop: true })}
      />,
    );

    const banner = screen.getByRole('alert');
    expect(banner).toHaveClass('redirect-banner');
    expect(banner).toHaveClass('is-loop');
    expect(banner).toHaveTextContent('Эта страница образует цикл перенаправлений.');
  });
});

function pageRead(overrides: Partial<PageRead> = {}): PageRead {
  return {
    id: 'page-1',
    slug: 'Аккардион',
    title: 'Аккардион',
    language: 'ru',
    current_revision: 'revision-1',
    media_urls: [],
    is_stub: false,
    created_at: '2026-06-20T10:00:00Z',
    updated_at: '2026-06-20T11:00:00Z',
    html: '<p>Город связан с <a class="wiki-link" href="#/%D0%92%D0%B8%D1%80%D0%B5%D0%BD%D0%BE%D1%80">Виренор</a> и <span class="missing-link">Нет страницы</span>.</p>',
    markdown: '[[Виренор]]',
    infobox: {
      items: [{ key: 'Столица', value: '[[Виренор]]' }],
      cover: {
        title: 'BLACK HORIZON 1908',
        kicker: '5 страниц',
        image: '/cover.png',
      },
    },
    links: [
      {
        target: 'Виренор',
        label: 'Виренор',
        slug: 'Виренор',
        title: 'Виренор',
        href: '#/Виренор',
        resolved: true,
      },
    ],
    headings: [],
    translations: [],
    published_at: '2026-06-20T12:00:00Z',
    ...overrides,
  };
}

function graphNode(title: string, overrides: Partial<GraphNode> = {}): GraphNode {
  return {
    id: title,
    page_id: `page-${title}`,
    slug: title,
    title,
    missing: false,
    stub: false,
    outbound_count: 0,
    inbound_count: 0,
    ...overrides,
  };
}
