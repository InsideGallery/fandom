import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { ApiEnvelope, ReportNode, ReportResponse } from '@/api/client';

import { Reports } from './Reports';

describe('Reports', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('renders the Reports heading and wanted tab active by default', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<ReportResponse>({ kind: 'wanted', nodes: [], total: 0 })),
    );

    render(<Reports />);

    expect(screen.getByRole('heading', { name: 'Reports', level: 1 })).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByRole('tab', { name: 'Wanted pages' })).toHaveAttribute(
        'aria-selected',
        'true',
      );
    });

    expect(screen.getByRole('tab', { name: 'Orphan pages' })).toHaveAttribute(
      'aria-selected',
      'false',
    );
    expect(screen.getByRole('tab', { name: 'Dead-end pages' })).toHaveAttribute(
      'aria-selected',
      'false',
    );
  });

  it('shows empty state when report has no nodes', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<ReportResponse>({ kind: 'wanted', nodes: [], total: 0 })),
    );

    render(<Reports />);

    await waitFor(() => {
      expect(screen.getByText('No pages in this report.')).toBeInTheDocument();
    });
  });

  it('renders a list of nodes from the report', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<ReportResponse>({
          kind: 'orphans',
          nodes: [
            reportNode('n1', 'Аккардион', 'akkardion', false),
            reportNode('n2', 'Виренор', 'virenor', false),
          ],
          total: 2,
        }),
      ),
    );

    render(<Reports onNavigate={vi.fn()} />);

    await waitFor(() => {
      expect(screen.getByRole('link', { name: 'Аккардион' })).toBeInTheDocument();
      expect(screen.getByRole('link', { name: 'Виренор' })).toBeInTheDocument();
    });
  });

  it('calls onNavigate when a node link is clicked', async () => {
    const onNavigate = vi.fn();
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<ReportResponse>({
          kind: 'orphans',
          nodes: [reportNode('n1', 'Аккардион', 'akkardion', false)],
          total: 1,
        }),
      ),
    );

    render(<Reports onNavigate={onNavigate} />);

    const link = await screen.findByRole('link', { name: 'Аккардион' });
    fireEvent.click(link);

    expect(onNavigate).toHaveBeenCalledWith('akkardion');
  });

  it('switches report kind when tab is clicked and refetches', async () => {
    let fetchCount = 0;
    vi.stubGlobal(
      'fetch',
      vi.fn(() => {
        fetchCount++;
        return jsonResponse<ReportResponse>({ kind: 'orphans', nodes: [], total: 0 });
      }),
    );

    render(<Reports />);

    await waitFor(() => {
      expect(fetchCount).toBeGreaterThanOrEqual(1);
    });

    fireEvent.click(screen.getByRole('tab', { name: 'Orphan pages' }));

    await waitFor(() => {
      expect(screen.getByRole('tab', { name: 'Orphan pages' })).toHaveAttribute(
        'aria-selected',
        'true',
      );
    });

    expect(fetchCount).toBeGreaterThanOrEqual(2);
  });

  it('shows error state when the request fails', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.reject(new Error('network error'))),
    );

    render(<Reports />);

    await waitFor(() => {
      expect(screen.getByText('network error')).toBeInTheDocument();
    });
  });
});

function reportNode(id: string, title: string, slug: string, missing: boolean): ReportNode {
  return {
    id,
    slug,
    title,
    missing,
    stub: false,
    outbound_count: 0,
    inbound_count: 0,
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
