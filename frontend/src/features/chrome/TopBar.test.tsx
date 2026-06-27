import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { TopBar } from './TopBar';

describe('TopBar', () => {
  it('renders the brand, search box, and personal tools slot', () => {
    const onNavigateHome = vi.fn();
    const onQueryChange = vi.fn();

    render(
      <TopBar
        query="акк"
        onNavigateHome={onNavigateHome}
        onQueryChange={onQueryChange}
        personalTools={<button type="button">Войти</button>}
      />,
    );

    fireEvent.click(screen.getByRole('link', { name: 'BLACK HORIZON 1908' }));
    expect(onNavigateHome).toHaveBeenCalledTimes(1);

    fireEvent.change(screen.getByRole('searchbox', { name: 'Поиск' }), {
      target: { value: 'вир' },
    });
    expect(onQueryChange).toHaveBeenCalledWith('вир');
    expect(screen.getByRole('button', { name: 'Войти' })).toBeInTheDocument();
  });
});
