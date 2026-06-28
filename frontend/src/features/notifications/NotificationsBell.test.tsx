import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { ApiEnvelope, NotificationListResponse } from '@/api/client';

import { NotificationsBell } from './NotificationsBell';

vi.mock('@/features/auth/AuthContext', () => ({
  useAuthContext: () => ({
    isAuthenticated: true,
    account: {
      id: 'contributor-1',
      email: 'user@example.com',
      role_id: 'contributor',
      extra_scopes: [],
    },
    token: 'test-token',
    status: 'authenticated',
    logout: vi.fn(),
    onUnauthorized: vi.fn(),
  }),
}));

describe('NotificationsBell', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.clearAllMocks();
  });

  it('renders the bell button when authenticated', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => notifResponse([], 0)),
    );

    render(<NotificationsBell />);

    await waitFor(() => {
      expect(screen.getByTestId('notifications-bell')).toBeInTheDocument();
    });
  });

  it('shows unread badge when there are unread notifications', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        notifResponse(
          [
            {
              id: 'n1',
              kind: 'proposal.approved',
              target_type: 'proposal',
              target_id: 'p1',
              summary: 'Proposal approved: My Page',
              read: false,
              created_at: '2026-06-28T10:00:00Z',
            },
          ],
          1,
        ),
      ),
    );

    render(<NotificationsBell />);

    await waitFor(() => {
      expect(screen.getByTestId('notifications-badge')).toBeInTheDocument();
    });

    expect(screen.getByTestId('notifications-badge').textContent).toBe('1');
  });

  it('opens dropdown on bell click and shows notifications', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        notifResponse(
          [
            {
              id: 'n1',
              kind: 'proposal.approved',
              target_type: 'proposal',
              target_id: 'p1',
              summary: 'Proposal approved: My Page',
              read: false,
              created_at: '2026-06-28T10:00:00Z',
            },
          ],
          1,
        ),
      ),
    );

    render(<NotificationsBell />);

    // Wait for initial load badge to appear.
    await waitFor(() => {
      expect(screen.getByTestId('notifications-badge')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /notifications/i }));

    await waitFor(() => {
      expect(screen.getByTestId('notifications-dropdown')).toBeInTheDocument();
    });

    expect(screen.getByText('Proposal approved: My Page')).toBeInTheDocument();
  });

  it('shows empty state when no notifications', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => notifResponse([], 0)),
    );

    render(<NotificationsBell />);

    await waitFor(() => {
      expect(screen.getByTestId('notifications-bell')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /notifications/i }));

    await waitFor(() => {
      expect(screen.getByTestId('notifications-dropdown')).toBeInTheDocument();
    });

    expect(screen.getByText(/no notifications/i)).toBeInTheDocument();
  });

  it('marks a notification as read when the mark-read button is clicked', async () => {
    let postCalled = false;

    vi.stubGlobal(
      'fetch',
      vi.fn((_url: string, init?: RequestInit) => {
        if ((init?.method ?? 'GET') === 'POST') {
          postCalled = true;
          return jsonOkResponse(null);
        }

        return notifResponse(
          [
            {
              id: 'n1',
              kind: 'proposal.rejected',
              target_type: 'proposal',
              target_id: 'p2',
              summary: 'Proposal rejected: p2',
              read: false,
              created_at: '2026-06-28T10:00:00Z',
            },
          ],
          1,
        );
      }),
    );

    render(<NotificationsBell />);

    // Open dropdown.
    await waitFor(() => expect(screen.getByTestId('notifications-badge')).toBeInTheDocument());
    fireEvent.click(screen.getByRole('button', { name: /notifications/i }));

    await waitFor(() => expect(screen.getByTestId('notifications-dropdown')).toBeInTheDocument());

    // Click mark-as-read button.
    fireEvent.click(screen.getByRole('button', { name: /mark as read/i }));

    await waitFor(() => {
      expect(postCalled).toBe(true);
    });
  });
});

function notifResponse(
  notifications: NotificationListResponse['notifications'],
  unread_count: number,
): Promise<Response> {
  return jsonOkResponse<NotificationListResponse>({ notifications, unread_count });
}

function jsonOkResponse<T>(data: T): Promise<Response> {
  const envelope: ApiEnvelope<T> = { ok: true, data };

  return Promise.resolve(
    new Response(JSON.stringify(envelope), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }),
  );
}
