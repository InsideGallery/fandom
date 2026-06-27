import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import type { Heading } from '@/api/client';

import { buildTocTree, TableOfContents } from './TableOfContents';

type BuildTocTreeCase = {
  name: string;
  headings: Heading[];
  expected: ReturnType<typeof buildTocTree>;
};

describe('buildTocTree', () => {
  it('nests headings under the last shallower heading and tolerates skipped levels', () => {
    const cases: BuildTocTreeCase[] = [
      {
        name: 'nested with skipped levels',
        headings: [
          heading(2, 'world', 'Мир'),
          heading(4, 'capital', 'Столица'),
          heading(3, 'history', 'История'),
          heading(5, 'war', 'Война'),
          heading(2, 'people', 'Народы'),
        ],
        expected: [
          {
            id: 'world',
            text: 'Мир',
            level: 2,
            children: [
              { id: 'capital', text: 'Столица', level: 4, children: [] },
              {
                id: 'history',
                text: 'История',
                level: 3,
                children: [{ id: 'war', text: 'Война', level: 5, children: [] }],
              },
            ],
          },
          { id: 'people', text: 'Народы', level: 2, children: [] },
        ],
      },
    ];

    for (const testCase of cases) {
      expect(buildTocTree(testCase.headings), testCase.name).toEqual(testCase.expected);
    }
  });
});

describe('TableOfContents', () => {
  it('toggles nested heading links', () => {
    render(<TableOfContents headings={tocHeadings()} />);

    const toc = screen.getByRole('navigation', { name: 'Содержание' });

    expect(within(toc).getByRole('link', { name: 'Мир' })).toHaveAttribute('href', '#world');
    expect(within(toc).getByRole('link', { name: 'Столица' })).toBeInTheDocument();

    fireEvent.click(within(toc).getByRole('button', { name: '[скрыть]' }));

    expect(within(toc).queryByRole('link', { name: 'Мир' })).not.toBeInTheDocument();
    expect(within(toc).getByRole('button', { name: '[показать]' })).toHaveAttribute(
      'aria-expanded',
      'false',
    );

    fireEvent.click(within(toc).getByRole('button', { name: '[показать]' }));

    expect(within(toc).getByRole('link', { name: 'Мир' })).toBeInTheDocument();
  });

  it('hides itself when there are fewer than three headings', () => {
    const { container } = render(<TableOfContents headings={tocHeadings().slice(0, 2)} />);

    expect(container).toBeEmptyDOMElement();
  });
});

function heading(level: number, id: string, text: string): Heading {
  return { level, id, text };
}

function tocHeadings(): Heading[] {
  return [
    heading(2, 'world', 'Мир'),
    heading(3, 'capital', 'Столица'),
    heading(2, 'people', 'Народы'),
  ];
}
