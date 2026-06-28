import { describe, expect, it } from 'vitest';

import { buildPath, matchRoute } from './routes';

describe('routes', () => {
  describe('matchRoute', () => {
    const cases: { path: string; expected: object }[] = [
      { path: '/login', expected: { kind: 'login' } },
      { path: '/register', expected: { kind: 'register' } },
      { path: '/account/password', expected: { kind: 'changePassword' } },
      { path: '/pages', expected: { kind: 'allPages' } },
      { path: '/categories', expected: { kind: 'categories' } },
      { path: '/categories/Персонажи', expected: { kind: 'category', name: 'Персонажи' } },
      {
        path: '/categories/%D0%9F%D0%B5%D1%80%D1%81%D0%BE%D0%BD%D0%B0%D0%B6%D0%B8',
        expected: { kind: 'category', name: 'Персонажи' },
      },
      { path: '/recent', expected: { kind: 'recentChanges' } },
      { path: '/propose', expected: { kind: 'newProposal' } },
      { path: '/moderation', expected: { kind: 'moderation', proposalID: null } },
      {
        path: '/moderation/proposals/abc123',
        expected: { kind: 'moderation', proposalID: 'abc123' },
      },
      {
        path: '/ru/pages/some-slug/edit',
        expected: { kind: 'editProposal', slug: 'some-slug', lang: 'ru' },
      },
      {
        path: '/en/pages/some-slug/history',
        expected: { kind: 'history', slug: 'some-slug', lang: 'en' },
      },
      {
        path: '/ru/pages/some-slug/history/rev1',
        expected: { kind: 'history', slug: 'some-slug', lang: 'ru', revisionID: 'rev1' },
      },
      {
        path: '/ru/pages/Аккардион',
        expected: { kind: 'reader', slug: 'Аккардион', lang: 'ru' },
      },
      { path: '/ru/', expected: { kind: 'reader', slug: null, lang: 'ru' } },
      { path: '/ru', expected: { kind: 'reader', slug: null, lang: 'ru' } },
      { path: '/en/', expected: { kind: 'reader', slug: null, lang: 'en' } },
      { path: '/', expected: { kind: 'reader', slug: null, lang: 'en' } },
      { path: '/unknown-path', expected: { kind: 'reader', slug: null, lang: 'en' } },
    ];

    for (const { path, expected } of cases) {
      it(`matches "${path}"`, () => {
        expect(matchRoute(path)).toMatchObject(expected);
      });
    }
  });

  describe('buildPath round-trip stability', () => {
    const paths = [
      '/login',
      '/register',
      '/account/password',
      '/pages',
      '/categories',
      '/categories/%D0%9F%D0%B5%D1%80%D1%81%D0%BE%D0%BD%D0%B0%D0%B6%D0%B8',
      '/recent',
      '/propose',
      '/moderation',
      '/moderation/proposals/abc123',
      '/ru/pages/some-slug/edit',
      '/ru/pages/some-slug/history',
      '/ru/pages/some-slug/history/rev1',
      '/ru/pages/Аккардион',
      '/ru/',
    ];

    for (const p of paths) {
      it(`"${p}" is stable`, () => {
        const once = buildPath(matchRoute(p));
        const twice = buildPath(matchRoute(once));
        expect(twice).toBe(once);
      });
    }
  });

  describe('buildPath', () => {
    it('produces home URL for null slug reader', () => {
      expect(buildPath({ kind: 'reader', slug: null, lang: 'ru' })).toBe('/ru/');
    });

    it('produces home URL when slug matches homeSlug', () => {
      expect(buildPath({ kind: 'reader', slug: 'main', lang: 'ru' }, 'main', 'ru')).toBe('/ru/');
    });

    it('uses contentLang for home URL when slug is null', () => {
      expect(buildPath({ kind: 'reader', slug: null, lang: 'en' }, undefined, 'uk')).toBe('/uk/');
    });

    it('encodes category name', () => {
      expect(buildPath({ kind: 'category', name: 'Персонажи' })).toBe(
        '/en/categories/%D0%9F%D0%B5%D1%80%D1%81%D0%BE%D0%BD%D0%B0%D0%B6%D0%B8',
      );
    });

    it('includes newProposal slug and title as query params', () => {
      expect(buildPath({ kind: 'newProposal', slug: 'test', title: 'Test' })).toBe(
        '/en/propose?slug=test&title=Test',
      );
    });

    it('omits newProposal query when no slug or title', () => {
      expect(buildPath({ kind: 'newProposal' })).toBe('/en/propose');
    });

    it('encodes moderation proposalID', () => {
      expect(buildPath({ kind: 'moderation', proposalID: 'abc123' })).toBe(
        '/en/moderation/proposals/abc123',
      );
    });

    it('returns moderation root for null proposalID', () => {
      expect(buildPath({ kind: 'moderation', proposalID: null })).toBe('/en/moderation');
    });

    it('includes revisionID in history path', () => {
      expect(buildPath({ kind: 'history', slug: 'my-page', lang: 'ru', revisionID: 'rev1' })).toBe(
        '/ru/pages/my-page/history/rev1',
      );
    });

    it('omits revisionID from history path when absent', () => {
      expect(buildPath({ kind: 'history', slug: 'my-page', lang: 'ru' })).toBe(
        '/ru/pages/my-page/history',
      );
    });
  });
});
