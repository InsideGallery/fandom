import { describe, expect, it } from 'vitest';

import { API, ASSETS, GRAPH, LIMITS, ROLES, SCOPES, SITE, STORAGE_KEYS } from './config';

describe('config', () => {
  it('exports API base URLs with expected defaults', () => {
    expect(API.wikiBase).toBe('/api/v1/wiki');
    expect(API.authBase).toBe('/api/v1/auth');
  });

  it('exports correct storage keys', () => {
    expect(STORAGE_KEYS.authToken).toBe('ackordion_auth_token');
    expect(STORAGE_KEYS.authAccount).toBe('ackordion_auth_account');
    expect(STORAGE_KEYS.pendingProposals).toBe('ackordion_pending_proposals');
  });

  it('exports SITE identity constants', () => {
    expect(SITE.title).toBe('BLACK HORIZON 1908');
    expect(SITE.brandPrimary).toBe('BLACK HORIZON');
    expect(SITE.brandSecondary).toBe('1908');
  });

  it('exports LIMITS', () => {
    expect(LIMITS.pageLimit).toBe(100);
    expect(LIMITS.proposalLimit).toBe(50);
    expect(LIMITS.maxStoredProposals).toBe(12);
    expect(LIMITS.titleMaxLength).toBe(512);
  });

  it('exports GRAPH geometry', () => {
    expect(GRAPH.size).toBe(300);
    expect(GRAPH.knownRadius).toBe(90);
    expect(GRAPH.missingRadius).toBe(126);
  });

  it('exports ROLES and SCOPES', () => {
    expect(ROLES.moderator).toBe('moderator');
    expect(ROLES.superadmin).toBe('superadmin');
    expect(SCOPES.adminOwnership).toBe('admin');
  });

  it('exports ASSETS with a non-empty storyCover URL', () => {
    expect(typeof ASSETS.storyCover).toBe('string');
    expect(ASSETS.storyCover.length).toBeGreaterThan(0);
  });
});
