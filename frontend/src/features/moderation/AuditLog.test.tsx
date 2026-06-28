import { render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { ApiEnvelope } from '@/api/client';
import { AuditLog } from './AuditLog';
import type { AuditLogResponse } from './api';

// Provide a minimal auth context so the component can check authentication state.
vi.mock('@/features/auth/AuthContext', () => ({
  useAuthContext: () => ({
    isAuthenticated: true,
    account: {
      id: 'mod-1',
      email: 'mod@example.com',
      role_id: 'moderator',
      extra_scopes: [],
      created_at: '',
      updated_at: '',
    },
    token: 'test-token',
    status: 'authenticated',
    logout: vi.fn(),
    onUnauthorized: vi.fn(),
  }),
}));

describe('AuditLog', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('shows loading then renders entries', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        jsonResponse<AuditLogResponse>({
          entries: [
            auditEntry(
              'e1',
              'proposal.approve',
              'mod@example.com',
              'proposal',
              'prop-1',
              'approved',
            ),
          ],
        }),
      ),
    );

    render(<AuditLog />);

    expect(screen.getByTestId('audit-log')).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByTestId('audit-log-list')).toBeInTheDocument();
      expect(screen.getByText('mod@example.com')).toBeInTheDocument();
    });
  });

  it('shows empty state when no entries', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonResponse<AuditLogResponse>({ entries: [] })),
    );

    render(<AuditLog />);

    await waitFor(() => {
      expect(screen.getByTestId('audit-log-empty')).toBeInTheDocument();
    });
  });

  it('shows error on fetch failure', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.reject(new Error('Network error'))),
    );

    render(<AuditLog />);

    await waitFor(() => {
      expect(screen.getByText('Network error')).toBeInTheDocument();
    });
  });
});

function auditEntry(
  id: string,
  action: string,
  actorName: string,
  targetType: string,
  targetId: string,
  summary?: string,
): AuditLogResponse['entries'][number] {
  return {
    id,
    at: '2026-06-29T10:00:00Z',
    actor_id: 'actor-1',
    actor_name: actorName,
    action,
    target_type: targetType,
    target_id: targetId,
    summary,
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
