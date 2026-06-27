import { useEffect, useState } from 'react';

import type { CategorySummary } from '@/api/client';
import { wikiApiClient } from '@/api/client';

export type CategoryIndexProps = {
  lang: string;
  onNavigate: (name: string) => void;
};

export function CategoryIndex({ lang, onNavigate }: CategoryIndexProps) {
  const [categories, setCategories] = useState<CategorySummary[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    setIsLoading(true);
    setError(null);

    wikiApiClient
      .listCategories(lang)
      .then((data) => {
        if (!cancelled) {
          setCategories(data);
          setIsLoading(false);
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : 'Не удалось загрузить категории.');
          setIsLoading(false);
        }
      });

    return () => {
      cancelled = true;
    };
  }, [lang]);

  return (
    <article className="note page-index" data-testid="category-index">
      <header className="note-header">
        <div className="note-kicker">
          <span>Индекс</span>
        </div>
        <h1>Категории</h1>
      </header>

      {isLoading ? <div className="empty-note">Загрузка категорий.</div> : null}
      {!isLoading && error ? <div className="empty-note">{error}</div> : null}
      {!isLoading && !error && categories.length === 0 ? (
        <div className="empty-note">Пока нет категорий.</div>
      ) : null}
      {!isLoading && !error && categories.length > 0 ? (
        <ul className="page-index-list">
          {categories.map((cat) => (
            <li key={cat.name}>
              <a
                href={`/categories/${encodeURIComponent(cat.name)}`}
                onClick={(event) => {
                  event.preventDefault();
                  onNavigate(cat.name);
                }}
              >
                <strong>{cat.name}</strong>
                <span>{cat.count} страниц</span>
              </a>
            </li>
          ))}
        </ul>
      ) : null}
    </article>
  );
}
