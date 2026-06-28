import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { locales } from '@/i18n';
import { LocaleProvider } from '@/i18n/LocaleProvider';

import { TopBar } from './TopBar';

function renderTopBar(props?: {
  personalTools?: React.ReactNode;
  onCreatePage?: () => void;
  onSelectLanguage?: (code: string) => void;
}) {
  const onNavigateHome = vi.fn();
  const onQueryChange = vi.fn();

  render(
    <LocaleProvider>
      <TopBar
        query=""
        onNavigateHome={onNavigateHome}
        onQueryChange={onQueryChange}
        onCreatePage={props?.onCreatePage}
        onSelectLanguage={props?.onSelectLanguage}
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

  it('calls onSelectLanguage on change so the route (not UI storage) drives the language', () => {
    const onSelectLanguage = vi.fn();
    renderTopBar({ onSelectLanguage });

    const switcher = screen.getByRole('combobox', { name: 'UI language' });
    fireEvent.change(switcher, { target: { value: 'ru' } });

    expect(onSelectLanguage).toHaveBeenCalledWith('ru');
    // The locale must not be persisted to UI storage — the route is the source of truth.
    expect(localStorage.getItem('ackordion_ui_locale')).toBeNull();
  });

  it('updates rendered chrome strings when locale switches', () => {
    localStorage.clear();
    renderTopBar();

    expect(screen.getByRole('searchbox', { name: 'Search' })).toBeInTheDocument();

    const switcher = screen.getByRole('combobox', { name: 'UI language' });
    fireEvent.change(switcher, { target: { value: 'ru' } });

    expect(screen.getByRole('searchbox', { name: 'Поиск' })).toBeInTheDocument();
  });

  it('shows the "Create page" button only when onCreatePage is provided', () => {
    localStorage.clear();
    const onCreatePage = vi.fn();
    renderTopBar({ onCreatePage });

    expect(screen.getByRole('button', { name: 'Create page' })).toBeInTheDocument();
  });

  it('calls onCreatePage when the button is clicked', () => {
    localStorage.clear();
    const onCreatePage = vi.fn();
    renderTopBar({ onCreatePage });

    fireEvent.click(screen.getByRole('button', { name: 'Create page' }));
    expect(onCreatePage).toHaveBeenCalledTimes(1);
  });

  it('does not render the "Create page" button when onCreatePage is not provided', () => {
    localStorage.clear();
    renderTopBar();

    expect(screen.queryByRole('button', { name: 'Create page' })).not.toBeInTheDocument();
  });

  it('syncs <html lang> to the active UI locale', () => {
    localStorage.clear();
    renderTopBar();

    expect(document.documentElement.lang).toBe('en');

    const switcher = screen.getByRole('combobox', { name: 'UI language' });
    fireEvent.change(switcher, { target: { value: 'uk' } });

    expect(document.documentElement.lang).toBe('uk');
  });

  it('calls onSelectLanguage instead of setLocale when provided', () => {
    localStorage.clear();
    const onSelectLanguage = vi.fn();

    render(
      <LocaleProvider>
        <TopBar
          query=""
          onNavigateHome={vi.fn()}
          onQueryChange={vi.fn()}
          onSelectLanguage={onSelectLanguage}
          personalTools={null}
        />
      </LocaleProvider>,
    );

    const switcher = screen.getByRole('combobox', { name: 'UI language' }) as HTMLSelectElement;
    fireEvent.change(switcher, { target: { value: 'ru' } });

    // onSelectLanguage was called with the chosen locale code
    expect(onSelectLanguage).toHaveBeenCalledTimes(1);
    expect(onSelectLanguage).toHaveBeenCalledWith('ru');
    // setLocale was NOT called — locale context remains 'en', select snaps back
    expect(switcher.value).toBe('en');
  });
});
