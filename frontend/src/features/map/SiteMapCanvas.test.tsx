import { render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { WikiGraph } from '@/api/client';

import { SiteMapCanvas } from './SiteMapCanvas';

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

describe('SiteMapCanvas', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders a canvas element without throwing', () => {
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(
      mockCtx as unknown as CanvasRenderingContext2D,
    );

    expect(() => {
      render(<SiteMapCanvas graph={mockGraph()} />);
    }).not.toThrow();

    const canvas = screen.getByTestId('site-map-canvas');
    expect(canvas.tagName).toBe('CANVAS');
  });

  it('renders a canvas with missing/stub nodes without throwing', () => {
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(
      mockCtx as unknown as CanvasRenderingContext2D,
    );

    const graph: WikiGraph = {
      nodes: [
        {
          id: 'n1',
          title: 'Аккардион',
          missing: false,
          stub: false,
          outbound_count: 3,
          inbound_count: 2,
        },
        {
          id: 'n2',
          title: 'Отсутствующий',
          missing: true,
          stub: false,
          outbound_count: 0,
          inbound_count: 1,
        },
        {
          id: 'n3',
          title: 'Заготовка',
          missing: false,
          stub: true,
          outbound_count: 1,
          inbound_count: 0,
        },
      ],
      edges: [
        { from: 'n1', to: 'n2' },
        { from: 'n1', to: 'n3' },
      ],
      adjacency: { n1: ['n2', 'n3'], n2: [], n3: [] },
      backlinks: { n1: [], n2: ['n1'], n3: ['n1'] },
    };

    expect(() => {
      render(<SiteMapCanvas graph={graph} />);
    }).not.toThrow();

    expect(screen.getByTestId('site-map-canvas')).toBeInTheDocument();
  });

  it('accepts an onNavigate prop without error', () => {
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(
      mockCtx as unknown as CanvasRenderingContext2D,
    );

    const onNavigate = vi.fn();

    expect(() => {
      render(<SiteMapCanvas graph={mockGraph()} onNavigate={onNavigate} />);
    }).not.toThrow();
  });
});

function mockGraph(): WikiGraph {
  return {
    nodes: [
      {
        id: 'n1',
        title: 'Node 1',
        missing: false,
        stub: false,
        outbound_count: 1,
        inbound_count: 0,
      },
      {
        id: 'n2',
        title: 'Node 2',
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
