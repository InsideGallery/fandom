import { renderHook, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { ApiEnvelope, WikiGraph } from '@/api/client';

import { useWikiGraph } from './useWikiGraph';

describe('useWikiGraph', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('starts in loading state and transitions to data on success', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<WikiGraph>(wikiGraph())),
    );

    const { result } = renderHook(() => useWikiGraph());

    expect(result.current.isLoading).toBe(true);
    expect(result.current.data).toBeNull();
    expect(result.current.error).toBeNull();

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    expect(result.current.data).toEqual(wikiGraph());
    expect(result.current.error).toBeNull();
  });

  it('transitions to error state when the fetch fails', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        Promise.resolve(
          new Response(
            JSON.stringify({ ok: false, error: { message: 'server error', code: 500 } }),
            {
              status: 500,
              headers: { 'Content-Type': 'application/json' },
            },
          ),
        ),
      ),
    );

    const { result } = renderHook(() => useWikiGraph());

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    expect(result.current.data).toBeNull();
    expect(result.current.error).toBe('server error');
  });
});

function wikiGraph(): WikiGraph {
  return {
    nodes: [
      {
        id: 'n1',
        title: 'Аккардион',
        missing: false,
        stub: false,
        outbound_count: 1,
        inbound_count: 0,
      },
      {
        id: 'n2',
        title: 'Виренор',
        missing: false,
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
