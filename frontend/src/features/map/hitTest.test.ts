import { describe, expect, it } from 'vitest';

import type { HitTestNode, Transform } from './hitTest';
import { hitTest } from './hitTest';

const identity: Transform = { x: 0, y: 0, k: 1 };

const nodes: HitTestNode[] = [
  { id: 'a', x: 100, y: 100, radius: 10 },
  { id: 'b', x: 200, y: 200, radius: 15 },
  { id: 'c', x: 300, y: 300, radius: 5 },
];

describe('hitTest — identity transform', () => {
  const cases = [
    { label: 'exact center of a', point: { x: 100, y: 100 }, expected: 'a' },
    { label: 'within radius of a (dist=9)', point: { x: 109, y: 100 }, expected: 'a' },
    { label: 'just outside radius of a (dist=11)', point: { x: 111, y: 100 }, expected: null },
    { label: 'within radius of b (dist≈14)', point: { x: 200, y: 214 }, expected: 'b' },
    { label: 'just outside radius of b (dist≈16)', point: { x: 200, y: 216 }, expected: null },
    { label: 'exact center of c', point: { x: 300, y: 300 }, expected: 'c' },
    { label: 'gap between a and b', point: { x: 150, y: 150 }, expected: null },
  ] as const;

  for (const { label, point, expected } of cases) {
    it(`${label} → ${String(expected)}`, () => {
      expect(hitTest(nodes, point, identity)).toBe(expected);
    });
  }
});

describe('hitTest — overlapping nodes picks nearest', () => {
  const overlapping: HitTestNode[] = [
    { id: 'close', x: 100, y: 100, radius: 20 },
    { id: 'far', x: 115, y: 100, radius: 20 },
  ];

  it('x=105 closer to "close" (dist=5 vs dist=10)', () => {
    expect(hitTest(overlapping, { x: 105, y: 100 }, identity)).toBe('close');
  });

  it('x=112 closer to "far" (dist=12 vs dist=3)', () => {
    expect(hitTest(overlapping, { x: 112, y: 100 }, identity)).toBe('far');
  });
});

describe('hitTest — edge cases', () => {
  it('returns null for empty array', () => {
    expect(hitTest([], { x: 100, y: 100 }, identity)).toBeNull();
  });

  it('skips nodes with undefined coordinates', () => {
    const mixed: HitTestNode[] = [
      { id: 'no-coords', x: undefined, y: undefined, radius: 10 },
      { id: 'real', x: 50, y: 50, radius: 10 },
    ];
    expect(hitTest(mixed, { x: 50, y: 50 }, identity)).toBe('real');
    expect(
      hitTest([{ id: 'only-missing', x: null, y: null, radius: 10 }], { x: 0, y: 0 }, identity),
    ).toBeNull();
  });
});

describe('hitTest — transform math (inverse-transform)', () => {
  const cases = [
    {
      label: 'translate(50,50): screen(150,150) → world(100,100) → hits a',
      transform: { x: 50, y: 50, k: 1 },
      point: { x: 150, y: 150 },
      expected: 'a',
    },
    {
      label: 'scale×2: screen(200,200) → world(100,100) → hits a',
      transform: { x: 0, y: 0, k: 2 },
      point: { x: 200, y: 200 },
      expected: 'a',
    },
    {
      label: 'translate(50,50)+scale×2: screen(250,250) → world(100,100) → hits a',
      transform: { x: 50, y: 50, k: 2 },
      point: { x: 250, y: 250 },
      expected: 'a',
    },
    {
      label: 'scale×0.5: screen(100,100) → world(200,200) → hits b',
      transform: { x: 0, y: 0, k: 0.5 },
      point: { x: 100, y: 100 },
      expected: 'b',
    },
    {
      label: 'scale×0.5: screen(50,50) → world(100,100) → hits a',
      transform: { x: 0, y: 0, k: 0.5 },
      point: { x: 50, y: 50 },
      expected: 'a',
    },
    {
      label: 'translate(-100,-100): screen(200,200) → world(300,300) → hits c',
      transform: { x: -100, y: -100, k: 1 },
      point: { x: 200, y: 200 },
      expected: 'c',
    },
    {
      label: 'miss: far outside all nodes → null',
      transform: { x: 0, y: 0, k: 1 },
      point: { x: 500, y: 500 },
      expected: null,
    },
  ] as const;

  for (const { label, transform, point, expected } of cases) {
    it(label, () => {
      expect(hitTest(nodes, point, transform)).toBe(expected);
    });
  }
});
