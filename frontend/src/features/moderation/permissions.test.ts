import { describe, expect, it } from 'vitest';

import type { AccountResponse } from '@/features/auth/api';

import { hasModeratorScope } from './permissions';

describe('hasModeratorScope', () => {
  it('allows canonical moderator roles and superadmin wildcard role', () => {
    expect(hasModeratorScope(account('moderator'))).toBe(true);
    expect(hasModeratorScope(account('superadmin'))).toBe(true);
  });

  it('allows an explicit moderation write scope', () => {
    expect(
      hasModeratorScope(account('contributor', ['write:admin:/api/v1/wiki/moderation/*'])),
    ).toBe(true);
  });

  it('rejects accounts without moderation scope', () => {
    expect(hasModeratorScope(account('contributor'))).toBe(false);
    expect(hasModeratorScope(account('admin'))).toBe(false);
  });
});

function account(roleID: string, extraScopes: string[] = []): AccountResponse {
  return {
    id: `account-${roleID}`,
    email: `${roleID}@example.com`,
    role_id: roleID,
    extra_scopes: extraScopes,
  };
}
