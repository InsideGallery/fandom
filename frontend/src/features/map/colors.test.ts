import { describe, expect, it } from 'vitest';

import { categoryColor, extractCategories, isNodeActive } from './colors';

describe('categoryColor', () => {
  const palette = ['#111111', '#222222', '#333333', '#444444', '#555555'];

  it('returns null for undefined category', () => {
    expect(categoryColor(undefined, palette)).toBeNull();
  });

  it('returns null for empty string category', () => {
    expect(categoryColor('', palette)).toBeNull();
  });

  it('returns null for empty palette', () => {
    expect(categoryColor('Персонажи', [])).toBeNull();
  });

  it('is deterministic — same input always produces same output', () => {
    const a = categoryColor('Персонажи', palette);
    const b = categoryColor('Персонажи', palette);
    expect(a).toBe(b);
  });

  it('returns a value from the palette', () => {
    for (const cat of ['alpha', 'beta', 'Места', 'Персонажи', 'Страны', '']) {
      if (!cat) continue;
      const color = categoryColor(cat, palette);
      expect(palette).toContain(color);
    }
  });

  it('maps different categories to potentially different colours', () => {
    const largePalette = ['#1', '#2', '#3', '#4', '#5', '#6', '#7', '#8', '#9', '#10'];
    const categories = ['alpha', 'beta', 'gamma', 'delta', 'epsilon', 'zeta'];
    const colors = new Set(categories.map((c) => categoryColor(c, largePalette)));
    // With 6 distinct strings and a 10-colour palette, expect at least 2 distinct colours
    expect(colors.size).toBeGreaterThan(1);
  });
});

describe('isNodeActive', () => {
  it('returns true when activeCategories is null (show all)', () => {
    expect(isNodeActive({ categories: ['Персонажи'] }, null)).toBe(true);
    expect(isNodeActive({}, null)).toBe(true);
  });

  it('returns true for node whose primary category is in the active set', () => {
    expect(isNodeActive({ categories: ['Персонажи'] }, new Set(['Персонажи']))).toBe(true);
  });

  it('returns false for node whose primary category is not in the active set', () => {
    expect(isNodeActive({ categories: ['Места'] }, new Set(['Персонажи']))).toBe(false);
  });

  it('returns true for node with no categories (uncategorised — always visible)', () => {
    expect(isNodeActive({}, new Set(['Персонажи']))).toBe(true);
  });

  it('returns true for node with empty categories array', () => {
    expect(isNodeActive({ categories: [] }, new Set(['Персонажи']))).toBe(true);
  });

  it('uses only the first/primary category for matching', () => {
    // Primary is "Места" (not in set) even though secondary "Персонажи" is active
    expect(isNodeActive({ categories: ['Места', 'Персонажи'] }, new Set(['Персонажи']))).toBe(
      false,
    );
  });
});

describe('extractCategories', () => {
  it('returns empty array for empty node list', () => {
    expect(extractCategories([])).toEqual([]);
  });

  it('returns empty array when no node has categories', () => {
    expect(extractCategories([{}, { categories: [] }])).toEqual([]);
  });

  it('extracts unique primary categories sorted alphabetically', () => {
    const nodes = [
      { categories: ['Страны'] },
      { categories: ['Персонажи', 'Главные'] },
      { categories: ['Страны'] }, // duplicate
      { categories: ['Места'] },
      {}, // no categories
    ];
    expect(extractCategories(nodes)).toEqual(['Места', 'Персонажи', 'Страны']);
  });

  it('only uses the first category per node', () => {
    const nodes = [{ categories: ['B', 'A'] }, { categories: ['A'] }];
    // Both have 'A' as secondary and 'B' as primary on first node — only primaries extracted
    expect(extractCategories(nodes)).toEqual(['A', 'B']);
  });
});
