import { fireEvent, render, screen, within } from '@testing-library/react';
import { useState } from 'react';
import { describe, expect, it, vi } from 'vitest';

import { SiteNav } from './SiteNav';

describe('SiteNav', () => {
  it('fires navigation callbacks and renders slots below the rail links', () => {
    const onNavigateHome = vi.fn();
    const onAllPages = vi.fn();
    const onCategories = vi.fn();
    const onRandom = vi.fn();
    const onRecentChanges = vi.fn();
    const onToggleGraph = vi.fn();

    render(
      <SiteNav
        graphVisible={false}
        homeSlug="Аккардион"
        tocSlot={<div>Содержание</div>}
        onAllPages={onAllPages}
        onCategories={onCategories}
        onMap={vi.fn()}
        onNavigateHome={onNavigateHome}
        onRandom={onRandom}
        onRecentChanges={onRecentChanges}
        onToggleGraph={onToggleGraph}
      >
        <div>Список страниц</div>
      </SiteNav>,
    );

    const nav = screen.getByRole('navigation', { name: 'Навигация' });

    fireEvent.click(within(nav).getByRole('link', { name: 'Главная' }));
    fireEvent.click(within(nav).getByRole('link', { name: 'Все страницы' }));
    fireEvent.click(within(nav).getByRole('link', { name: 'Категории' }));
    fireEvent.click(within(nav).getByRole('link', { name: 'Случайная страница' }));
    fireEvent.click(within(nav).getByRole('link', { name: 'Свежие правки' }));
    fireEvent.click(within(nav).getByRole('button', { name: 'Связи' }));

    expect(onNavigateHome).toHaveBeenCalledTimes(1);
    expect(onAllPages).toHaveBeenCalledTimes(1);
    expect(onCategories).toHaveBeenCalledTimes(1);
    expect(onRandom).toHaveBeenCalledTimes(1);
    expect(onRecentChanges).toHaveBeenCalledTimes(1);
    expect(onToggleGraph).toHaveBeenCalledTimes(1);
    expect(within(nav).getByText('Список страниц')).toBeInTheDocument();
    expect(within(nav).getByText('Содержание')).toBeInTheDocument();
  });

  it('reflects the controlled graph toggle state in aria-pressed', () => {
    render(<ControlledSiteNav />);

    const toggle = screen.getByRole('button', { name: 'Связи' });

    expect(toggle).toHaveAttribute('aria-pressed', 'false');
    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute('aria-pressed', 'true');
  });

  it('uses a supplied graph label for the toggle text', () => {
    render(
      <SiteNav
        graphLabel="Связи 2/3"
        graphVisible={false}
        onAllPages={() => undefined}
        onCategories={() => undefined}
        onMap={() => undefined}
        onNavigateHome={() => undefined}
        onRandom={() => undefined}
        onRecentChanges={() => undefined}
        onToggleGraph={() => undefined}
      />,
    );

    expect(screen.getByRole('button', { name: 'Связи 2/3' })).toBeInTheDocument();
  });
});

function ControlledSiteNav() {
  const [graphVisible, setGraphVisible] = useState(false);

  return (
    <SiteNav
      graphVisible={graphVisible}
      onAllPages={() => undefined}
      onCategories={() => undefined}
      onMap={() => undefined}
      onNavigateHome={() => undefined}
      onRandom={() => undefined}
      onRecentChanges={() => undefined}
      onToggleGraph={() => setGraphVisible((visible) => !visible)}
    />
  );
}
