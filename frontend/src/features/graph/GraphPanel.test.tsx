import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import type { GraphNode, PageGraph } from '@/api/client';

import { GraphPanel } from './GraphPanel';

describe('GraphPanel', () => {
  it('renders the deterministic radial graph, counts, backlinks, and node navigation', () => {
    const onNavigate = vi.fn();

    render(<GraphPanel pageGraph={pageGraph()} onNavigate={onNavigate} />);

    expect(screen.getByTestId('link-count')).toHaveTextContent('2 / 1');

    const svg = screen.getByTestId('graph-svg');
    expect(svg).toHaveAttribute('viewBox', '0 0 300 300');

    const activeNode = svg.querySelector('[data-node-id="Аккардион"]');
    const outboundNode = svg.querySelector('[data-node-id="Виренор"]');
    const missingNode = svg.querySelector('[data-node-id="Тень"]');

    expect(activeNode).toHaveAttribute('transform', 'translate(150 60)');
    expect(activeNode).toHaveAttribute('data-clickable', 'true');
    expect(activeNode?.querySelector('circle')).toHaveAttribute('r', '8');
    expect(outboundNode).toHaveAttribute('transform', 'translate(150 240)');
    expect(missingNode).toHaveAttribute('transform', 'translate(150 24)');
    expect(missingNode).toHaveClass('is-missing');
    expect(missingNode).toHaveAttribute('data-clickable', 'false');

    const activeEdges = svg.querySelectorAll('.graph-edge[data-active="true"]');
    expect(activeEdges).toHaveLength(2);

    fireEvent.click(outboundNode as Element);
    expect(onNavigate).toHaveBeenCalledWith('Виренор');

    const backlinkList = screen.getByRole('list');
    fireEvent.click(within(backlinkList).getByRole('link', { name: 'Башня' }));
    expect(onNavigate).toHaveBeenCalledWith('Башня');
  });

  it('calls the close handler from the panel header affordance', () => {
    const onClose = vi.fn();

    render(<GraphPanel pageGraph={pageGraph()} onClose={onClose} />);

    fireEvent.click(screen.getByRole('button', { name: 'Hide relations' }));

    expect(onClose).toHaveBeenCalledTimes(1);
  });
});

function pageGraph(): PageGraph {
  return {
    center: graphNode('Аккардион', {
      outbound_count: 2,
      inbound_count: 1,
    }),
    graph: {
      nodes: [
        graphNode('Аккардион', {
          outbound_count: 2,
          inbound_count: 1,
        }),
        graphNode('Виренор', {
          inbound_count: 1,
        }),
        graphNode('Тень', {
          missing: true,
        }),
      ],
      edges: [
        { from: 'Аккардион', to: 'Виренор' },
        { from: 'Аккардион', to: 'Тень' },
      ],
      adjacency: {
        Аккардион: ['Виренор', 'Тень'],
        Виренор: [],
        Тень: [],
      },
      backlinks: {
        Аккардион: ['Башня'],
        Виренор: ['Аккардион'],
        Тень: ['Аккардион'],
      },
    },
    backlinks: [graphNode('Башня')],
  };
}

function graphNode(id: string, overrides: Partial<GraphNode> = {}): GraphNode {
  const missing = overrides.missing ?? false;

  return {
    id,
    page_id: missing ? undefined : `page-${id}`,
    slug: missing ? undefined : id,
    title: id,
    missing,
    stub: overrides.stub ?? false,
    outbound_count: overrides.outbound_count ?? 0,
    inbound_count: overrides.inbound_count ?? 0,
  };
}
