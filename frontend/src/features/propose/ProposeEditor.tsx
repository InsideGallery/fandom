import { type FormEvent, useEffect, useMemo, useState } from 'react';

import type { PageRead } from '@/api/client';
import { LIMITS } from '@/config';
import { useAuthContext } from '@/features/auth/AuthContext';
import { slugify } from '@/lib/slug';

import { createProposeApiClient, type MediaUploadResponse, type ProposalResponse } from './api';
import { MarkdownPreview } from './MarkdownPreview';

export type ProposeEditorProps = {
  mode: 'new' | 'edit';
  initialSlug?: string;
  initialTitle?: string;
  language?: string;
  translationGroup?: string;
  isPageLoading?: boolean;
  page?: PageRead | null;
  onCancel?: () => void;
  onLogin?: () => void;
  onRegister?: () => void;
  onSubmitted?: (proposal: ProposalResponse) => void;
};

export function ProposeEditor({
  mode,
  initialSlug,
  initialTitle,
  language,
  translationGroup,
  isPageLoading = false,
  page,
  onCancel,
  onLogin,
  onRegister,
  onSubmitted,
}: ProposeEditorProps) {
  const auth = useAuthContext();
  const api = useMemo(() => createProposeApiClient(() => auth.token), [auth.token]);
  const [title, setTitle] = useState('');
  const [slug, setSlug] = useState('');
  const [markdown, setMarkdown] = useState('');
  const [summary, setSummary] = useState('');
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [uploadError, setUploadError] = useState<string | null>(null);
  const [submittedProposal, setSubmittedProposal] = useState<ProposalResponse | null>(null);
  const [uploadedMedia, setUploadedMedia] = useState<MediaUploadResponse[]>([]);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [isUploading, setIsUploading] = useState(false);

  useEffect(() => {
    setSubmitError(null);
    setUploadError(null);
    setSubmittedProposal(null);
    setUploadedMedia([]);
    setSummary('');

    if (mode === 'edit' && page) {
      setTitle(page.title);
      setSlug(page.slug);
      setMarkdown(page.markdown ?? '');
      return;
    }

    if (mode === 'new') {
      const titleValue = initialTitle?.trim() ?? '';
      const slugValue = initialSlug?.trim() || (titleValue ? defaultSlug(titleValue) : '');

      setTitle(titleValue);
      setSlug(slugValue);
      setMarkdown('');
    }
  }, [mode, page, initialSlug, initialTitle]);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();

    if (!auth.isAuthenticated) {
      setSubmitError('Войдите, чтобы отправить предложение.');
      return;
    }

    setSubmitError(null);
    setSubmittedProposal(null);
    setIsSubmitting(true);

    try {
      const proposal = await api.createProposal(
        mode === 'new'
          ? {
              kind: 'new',
              title,
              slug,
              proposed_markdown: markdown,
              summary,
              language: language || undefined,
              translation_group: translationGroup || undefined,
            }
          : {
              kind: 'edit',
              page_id: page?.id,
              base_revision: page?.current_revision,
              proposed_markdown: markdown,
              summary,
            },
      );

      setSubmittedProposal(proposal);
      onSubmitted?.(proposal);
    } catch (error) {
      if (isUnauthorizedError(error)) {
        setSubmitError('Сессия истекла. Войдите снова.');
        auth.onUnauthorized();
        return;
      }

      setSubmitError(errorMessage(error, 'Не удалось отправить предложение.'));
    } finally {
      setIsSubmitting(false);
    }
  }

  async function handleUpload(file: File | undefined) {
    if (!file) {
      return;
    }

    setUploadError(null);
    setIsUploading(true);

    try {
      const media = await api.uploadMedia({
        file,
        pageID: mode === 'edit' ? page?.id : undefined,
      });
      setUploadedMedia((current) => [media, ...current]);
      setMarkdown((current) => appendImageMarkdown(current, file.name, media.url));
    } catch (error) {
      if (isUnauthorizedError(error)) {
        auth.onUnauthorized();
        return;
      }

      setUploadError(errorMessage(error, 'Не удалось загрузить изображение.'));
    } finally {
      setIsUploading(false);
    }
  }

  const isEditUnavailable = mode === 'edit' && !page;
  const canSubmit =
    auth.isAuthenticated &&
    !isSubmitting &&
    !isPageLoading &&
    !isEditUnavailable &&
    markdown.trim() !== '' &&
    (mode === 'edit' || title.trim() !== '');

  return (
    <section className="editor-workspace" aria-labelledby="proposal-title">
      <header className="editor-header">
        <div>
          <p>{mode === 'new' ? 'New proposal' : 'Edit proposal'}</p>
          <h1 id="proposal-title">
            {mode === 'new' ? 'Новая страница' : `Правка: ${page?.title ?? slug}`}
          </h1>
        </div>

        <div className="editor-header-actions">
          <button type="button" onClick={onCancel}>
            Отмена
          </button>
        </div>
      </header>

      {!auth.isAuthenticated ? (
        <div className="auth-required">
          <strong>Нужен вход участника.</strong>
          <span>Правки сохраняются как предложения и ждут модерации.</span>
          <div className="form-actions">
            <button className="primary-action" type="button" onClick={onLogin}>
              Войти
            </button>
            <button className="text-action" type="button" onClick={onRegister}>
              Регистрация
            </button>
          </div>
        </div>
      ) : null}

      {isPageLoading ? <div className="empty-note">Загрузка страницы для правки.</div> : null}
      {isEditUnavailable && !isPageLoading ? (
        <div className="empty-note">Страница для правки не найдена.</div>
      ) : null}

      <form className="proposal-editor" onSubmit={handleSubmit}>
        <div className="proposal-fields">
          {mode === 'new' ? (
            <div className="proposal-meta-grid">
              <label>
                <span>Название</span>
                <input
                  value={title}
                  onChange={(event) => {
                    setTitle(event.target.value);
                    setSlug((current) => current || defaultSlug(event.target.value));
                  }}
                  required
                />
              </label>

              <label>
                <span>Slug</span>
                <input value={slug} onChange={(event) => setSlug(event.target.value)} />
              </label>
            </div>
          ) : (
            <div className="proposal-target" data-testid="proposal-target">
              <span>Целевая страница</span>
              <strong>{page?.title ?? slug}</strong>
              {page?.current_revision ? <small>{page.current_revision}</small> : null}
            </div>
          )}

          <label>
            <span>Краткое описание</span>
            <input
              value={summary}
              maxLength={LIMITS.titleMaxLength}
              onChange={(event) => setSummary(event.target.value)}
              placeholder="Что изменилось"
            />
          </label>

          <label className="markdown-field">
            <span>Markdown</span>
            <textarea
              aria-label="Markdown"
              value={markdown}
              onChange={(event) => setMarkdown(event.target.value)}
              spellCheck={false}
              required
            />
          </label>

          <div className="media-widget">
            <label>
              <span>Изображение</span>
              <input
                accept="image/jpeg,image/png,image/webp"
                aria-label="Загрузить изображение"
                type="file"
                onChange={(event) => {
                  void handleUpload(event.target.files?.[0]);
                  event.target.value = '';
                }}
              />
            </label>
            <span>{isUploading ? 'Загрузка изображения' : 'JPEG, PNG или WebP до 10 MB'}</span>
            {uploadError ? <div className="form-error">{uploadError}</div> : null}
            {uploadedMedia.length > 0 ? (
              <ul className="uploaded-media-list">
                {uploadedMedia.map((media) => (
                  <li key={media.key}>
                    <a href={media.url}>{media.key}</a>
                  </li>
                ))}
              </ul>
            ) : null}
          </div>
        </div>

        <section className="proposal-preview" aria-label="Предпросмотр">
          <div className="proposal-preview-header">
            <span>Предпросмотр</span>
          </div>
          <MarkdownPreview markdown={markdown} />
        </section>

        {submitError ? <div className="form-error proposal-submit-error">{submitError}</div> : null}

        {submittedProposal ? (
          <div className="proposal-status" data-testid="proposal-status">
            <strong>Ожидает модерации</strong>
            <span>{submittedProposal.id}</span>
          </div>
        ) : null}

        <div className="proposal-submit-row">
          <button className="primary-action" type="submit" disabled={!canSubmit}>
            {isSubmitting ? 'Отправляем' : 'Отправить предложение'}
          </button>
        </div>
      </form>
    </section>
  );
}

function isUnauthorizedError(error: unknown): boolean {
  return (
    Boolean(error) &&
    typeof error === 'object' &&
    'status' in (error as object) &&
    (error as { status: number }).status === 401
  );
}

function appendImageMarkdown(markdown: string, fileName: string, url: string): string {
  const alt = fileName.replace(/\.[^.]+$/, '').trim() || 'image';
  const imageMarkdown = `![${alt}](${url})`;
  const trimmed = markdown.trimEnd();

  return trimmed ? `${trimmed}\n\n${imageMarkdown}\n` : `${imageMarkdown}\n`;
}

function defaultSlug(title: string): string {
  return slugify(title);
}

function errorMessage(error: unknown, fallback: string): string {
  if (error instanceof Error && error.message) {
    return error.message;
  }

  return fallback;
}
