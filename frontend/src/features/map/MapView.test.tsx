import { render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { ApiEnvelope, WikiGraph } from '@/api/client';

import { MapView } from './MapView';

const mockCtx = {
  clearRect: vi.fn(),
  beginPath: vi.fn(),
  moveTo: vi.fn(),
  lineTo: vi.fn(),
  stroke: vi.fn(),
  arc: vi.fn(),
  fill: vi.fn(),
  fillText: vi.fn(),
  setLineDash: vi.fn(),
  save: vi.fn(),
  restore: vi.fn(),
  translate: vi.fn(),
  scale: vi.fn(),
  strokeStyle: '',
  fillStyle: '',
  globalAlpha: 1,
  lineWidth: 1,
  font: '',
};

describe('MapView', () => {
  beforeEach(() => {
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(
      mockCtx as unknown as CanvasRenderingContext2D,
    );
    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<WikiGraph>(wikiGraph())),
    );
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it('renders the heading and canvas after data loads', async () => {
    render(<MapView />);

    expect(screen.getByTestId('map-view')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Карта мира', level: 1 })).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByTestId('site-map-canvas')).toBeInTheDocument();
    });
  });

  it('shows loading state before data arrives', () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise<Response>(() => {})),
    );

    render(<MapView />);

    expect(screen.getByText('Загрузка карты.')).toBeInTheDocument();
    expect(screen.queryByTestId('site-map-canvas')).not.toBeInTheDocument();
  });

  it('shows error message when fetch fails', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        Promise.resolve(
          new Response(JSON.stringify({ ok: false, error: { message: 'нет данных', code: 500 } }), {
            status: 500,
            headers: { 'Content-Type': 'application/json' },
          }),
        ),
      ),
    );

    render(<MapView />);

    await waitFor(() => {
      expect(screen.getByText('нет данных')).toBeInTheDocument();
    });

    expect(screen.queryByTestId('site-map-canvas')).not.toBeInTheDocument();
  });

  it('renders an accessible node list with navigable node links', async () => {
    render(<MapView />);

    await waitFor(() => {
      expect(
        screen.getByRole('list', { name: 'Ссылки на страницы карты мира' }),
      ).toBeInTheDocument();
    });

    expect(screen.getByRole('link', { name: 'Аккардион' })).toBeInTheDocument();
  });
});

function wikiGraph(): WikiGraph {
  return {
    nodes: [
      {
        id: 'n1',
        slug: 'Аккардион',
        title: 'Аккардион',
        missing: false,
        stub: false,
        outbound_count: 1,
        inbound_count: 0,
      },
      {
        id: 'n2',
        title: 'Отсутствующий',
        missing: true,
        stub: false,
        outbound_count: 0,
        inbound_count: 1,
      },
    ],
    edges: [{ from: 'n1', to: 'n2' }],
    adjacency: { n1: ['n2'], n2: [] },
    backlinks: { n1: [], n2: ['n1'] },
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
