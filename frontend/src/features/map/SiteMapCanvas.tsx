import type { SimulationLinkDatum, SimulationNodeDatum } from 'd3-force';
import { forceCenter, forceCollide, forceLink, forceManyBody, forceSimulation } from 'd3-force';
import { useEffect, useRef } from 'react';

import type { GraphNode, WikiGraph } from '@/api/client';
import { MAP } from '@/config';

export type SiteMapCanvasProps = {
  graph: WikiGraph;
  onNavigate?: (slug: string) => void;
};

type SimNode = SimulationNodeDatum & GraphNode & { radius: number };
type SimLink = SimulationLinkDatum<SimNode>;

function isMissingNode(node: GraphNode): boolean {
  return node.missing || node.stub;
}

function nodeRadius(node: GraphNode): number {
  const linkCount = node.inbound_count + node.outbound_count;
  return Math.max(
    MAP.minRadius,
    Math.min(MAP.maxRadius, MAP.minRadius + linkCount * MAP.radiusScale),
  );
}

export function SiteMapCanvas({ graph, onNavigate: _onNavigate }: SiteMapCanvasProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;

    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const rootStyle = getComputedStyle(document.documentElement);
    const ink = rootStyle.getPropertyValue('--ink').trim() || '#17221f';
    const muted = rootStyle.getPropertyValue('--muted').trim() || '#66736f';
    const crimson = rootStyle.getPropertyValue('--crimson').trim() || '#9b2432';

    const width = canvas.clientWidth || MAP.defaultWidth;
    const height = canvas.clientHeight || MAP.defaultHeight;
    canvas.width = width;
    canvas.height = height;

    const nodes: SimNode[] = graph.nodes.map((node) => ({
      ...node,
      radius: nodeRadius(node),
    }));

    const nodeById = new Map<string, SimNode>(nodes.map((n) => [n.id, n]));

    const links: SimLink[] = graph.edges
      .filter((e) => nodeById.has(e.from) && nodeById.has(e.to))
      .map((e) => ({ source: e.from, target: e.to }));

    function draw() {
      if (!ctx) return;

      ctx.clearRect(0, 0, width, height);

      ctx.beginPath();
      ctx.strokeStyle = muted;
      ctx.globalAlpha = 0.4;
      ctx.lineWidth = 1;
      for (const link of links) {
        const s = link.source;
        const t = link.target;
        // d3-force resolves string IDs to node objects before first tick
        if (typeof s !== 'object' || s === null || typeof t !== 'object' || t === null) continue;
        if (s.x == null || s.y == null || t.x == null || t.y == null) continue;
        ctx.moveTo(s.x, s.y);
        ctx.lineTo(t.x, t.y);
      }
      ctx.stroke();
      ctx.globalAlpha = 1;

      for (const node of nodes) {
        if (node.x == null || node.y == null) continue;
        const r = node.radius;
        const missing = isMissingNode(node);

        ctx.beginPath();
        ctx.arc(node.x, node.y, r, 0, Math.PI * 2);

        if (missing) {
          ctx.setLineDash([3, 3]);
          ctx.strokeStyle = muted;
          ctx.lineWidth = 1.5;
          ctx.stroke();
          ctx.setLineDash([]);
        } else {
          ctx.fillStyle = crimson;
          ctx.fill();
        }

        if (r >= MAP.labelMinRadius) {
          ctx.font = MAP.labelFont;
          ctx.fillStyle = ink;
          ctx.fillText(node.title, node.x + r + 3, node.y + 4);
        }
      }
    }

    const simulation = forceSimulation<SimNode>(nodes)
      .force(
        'link',
        forceLink<SimNode, SimLink>(links)
          .id((d) => d.id)
          .distance(MAP.linkDistance),
      )
      .force('charge', forceManyBody<SimNode>().strength(MAP.charge))
      .force('center', forceCenter<SimNode>(width / 2, height / 2))
      .force(
        'collide',
        forceCollide<SimNode>((d) => d.radius + MAP.collideGap),
      )
      .alphaDecay(MAP.alphaDecay)
      .on('tick', draw);

    return () => {
      simulation.stop();
    };
  }, [graph]);

  return (
    <div className="site-map-canvas-container">
      <canvas
        ref={canvasRef}
        className="site-map-canvas"
        data-testid="site-map-canvas"
        aria-label="Карта мира"
      />
    </div>
  );
}
