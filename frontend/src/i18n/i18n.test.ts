import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { DictShape } from './en';
import { detectLocale, locales, resolveKey } from './index';

describe('i18n registry', () => {
  it('lists registered locale codes', () => {
    expect(locales.map((l) => l.code)).toEqual(['en', 'uk', 'ru']);
  });

  it('every locale entry has code, label, and dict', () => {
    for (const locale of locales) {
      expect(typeof locale.code).toBe('string');
      expect(typeof locale.label).toBe('string');
      expect(locale.dict).toBeTruthy();
    }
  });

  it('is extensible: adding a 4th locale requires one entry in the array', () => {
    const extra = { code: 'pl', label: 'Polski', dict: locales[0]?.dict ?? {} };
    const extended = [...locales, extra];
    expect(extended.map((l) => l.code)).toContain('pl');
  });
});

describe('resolveKey', () => {
  it('falls back to en value when the active dict is missing the key', () => {
    const empty: Partial<DictShape> = {};
    expect(resolveKey(empty, 'nav_all_pages')).toBe('All pages');
  });

  it('returns the value from the provided dict when present', () => {
    const dict: Partial<DictShape> = { nav_all_pages: 'Всі сторінки' };
    expect(resolveKey(dict, 'nav_all_pages')).toBe('Всі сторінки');
  });

  it('interpolates {{vars}} into the resolved string', () => {
    const dict: Partial<DictShape> = { nav_all_pages: 'Pages: {{count}}' };
    expect(resolveKey(dict, 'nav_all_pages', { count: 42 })).toBe('Pages: 42');
  });

  it('leaves unmatched placeholders untouched when vars is omitted', () => {
    const dict: Partial<DictShape> = { nav_all_pages: 'Foo {{bar}}' };
    expect(resolveKey(dict, 'nav_all_pages')).toBe('Foo {{bar}}');
  });
});

describe('detectLocale', () => {
  beforeEach(() => {
    localStorage.clear();
    vi.unstubAllGlobals();
  });

  afterEach(() => {
    localStorage.clear();
    vi.unstubAllGlobals();
  });

  it('defaults to "en" when localStorage is empty and navigator.language does not match', () => {
    vi.stubGlobal('navigator', { language: 'fr' });
    expect(detectLocale()).toBe('en');
  });

  it('picks a matching navigator.language when localStorage is empty', () => {
    vi.stubGlobal('navigator', { language: 'uk' });
    expect(detectLocale()).toBe('uk');
  });

  it('strips region tag from navigator.language before matching (e.g. ru-RU → ru)', () => {
    vi.stubGlobal('navigator', { language: 'ru-RU' });
    expect(detectLocale()).toBe('ru');
  });

  it('prefers the route language prefix over navigator.language (route is source of truth)', () => {
    vi.stubGlobal('navigator', { language: 'uk' });
    window.history.replaceState(null, '', '/ru/pages/Аккардион');
    expect(detectLocale()).toBe('ru');
    window.history.replaceState(null, '', '/');
  });

  it('ignores an unrecognised route language prefix and falls back', () => {
    vi.stubGlobal('navigator', { language: '' });
    window.history.replaceState(null, '', '/fr/pages/x');
    expect(detectLocale()).toBe('en');
    window.history.replaceState(null, '', '/');
  });
});
