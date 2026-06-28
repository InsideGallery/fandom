import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { locales } from '@/i18n';
import { LocaleProvider } from '@/i18n/LocaleProvider';

import { TopBar } from './TopBar';

function renderTopBar(props?: { personalTools?: React.ReactNode }) {
  const onNavigateHome = vi.fn();
  const onQueryChange = vi.fn();

  render(
    <LocaleProvider>
      <TopBar
        query=""
        onNavigateHome={onNavigateHome}
        onQueryChange={onQueryChange}
        personalTools={props?.personalTools ?? null}
      />
    </LocaleProvider>,
  );

  return { onNavigateHome, onQueryChange };
}

describe('TopBar', () => {
  it('renders the brand, search box, and personal tools slot', () => {
    const { onNavigateHome, onQueryChange } = renderTopBar({
      personalTools: <button type="button">Войти</button>,
    });

    fireEvent.click(screen.getByRole('link', { name: 'BLACK HORIZON 1908' }));
    expect(onNavigateHome).toHaveBeenCalledTimes(1);

    fireEvent.change(screen.getByRole('searchbox', { name: 'Search' }), {
      target: { value: 'вир' },
    });
    expect(onQueryChange).toHaveBeenCalledWith('вир');
    expect(screen.getByRole('button', { name: 'Войти' })).toBeInTheDocument();
  });

  it('renders one option per locale in the registry — no hardcoded list', () => {
    renderTopBar();

    const switcher = screen.getByRole('combobox', { name: 'UI language' });
    const options = Array.from(switcher.querySelectorAll('option'));

    expect(options).toHaveLength(locales.length);
    for (const entry of locales) {
      expect(options.some((o) => o.value === entry.code && o.textContent === entry.label)).toBe(
        true,
      );
    }
  });

  it('defaults to English — select value is "en" on first render', () => {
    localStorage.clear();
    renderTopBar();

    const switcher = screen.getByRole('combobox', { name: 'UI language' }) as HTMLSelectElement;
    expect(switcher.value).toBe('en');
  });

  it('persists the chosen locale to localStorage on change', () => {
    localStorage.clear();
    renderTopBar();

    const switcher = screen.getByRole('combobox', { name: 'UI language' });
    fireEvent.change(switcher, { target: { value: 'ru' } });

    expect(localStorage.getItem('ackordion_ui_locale')).toBe('ru');
  });

  it('updates rendered chrome strings when locale switches', () => {
    localStorage.clear();
    renderTopBar();

    expect(screen.getByRole('searchbox', { name: 'Search' })).toBeInTheDocument();

    const switcher = screen.getByRole('combobox', { name: 'UI language' });
    fireEvent.change(switcher, { target: { value: 'ru' } });

    expect(screen.getByRole('searchbox', { name: 'Поиск' })).toBeInTheDocument();
  });

  it('syncs <html lang> to the active UI locale', () => {
    localStorage.clear();
    renderTopBar();

    expect(document.documentElement.lang).toBe('en');

    const switcher = screen.getByRole('combobox', { name: 'UI language' });
    fireEvent.change(switcher, { target: { value: 'uk' } });

    expect(document.documentElement.lang).toBe('uk');
  });
});
