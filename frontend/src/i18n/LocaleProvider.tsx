import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from 'react';

import { STORAGE_KEYS } from '@/config';

import type { DictKey, DictShape } from './en';
import { detectLocale, locales, resolveKey } from './index';

type LocaleContextValue = {
  locale: string;
  setLocale: (code: string) => void;
};

const LocaleContext = createContext<LocaleContextValue>({
  locale: 'en',
  setLocale: () => undefined,
});

export function LocaleProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<string>(() => detectLocale());

  const setLocale = useCallback((code: string) => {
    if (locales.some((l) => l.code === code)) {
      localStorage.setItem(STORAGE_KEYS.uiLocale, code);
      setLocaleState(code);
    }
  }, []);

  useEffect(() => {
    document.documentElement.lang = locale;
  }, [locale]);

  const value = useMemo(() => ({ locale, setLocale }), [locale, setLocale]);

  return <LocaleContext.Provider value={value}>{children}</LocaleContext.Provider>;
}

export function useLocale(): LocaleContextValue {
  return useContext(LocaleContext);
}

export function useT(): (key: DictKey, vars?: Record<string, string | number>) => string {
  const { locale } = useLocale();
  const dict: Partial<DictShape> = useMemo(
    () => locales.find((l) => l.code === locale)?.dict ?? {},
    [locale],
  );

  return useCallback(
    (key: DictKey, vars?: Record<string, string | number>) => resolveKey(dict, key, vars),
    [dict],
  );
}
