import { type ReactNode, useEffect, useMemo, useState } from 'react';

import { LIMITS } from '@/config';
import { useAuthContext } from '@/features/auth/AuthContext';
import { UnifiedDiffView } from '@/features/diff/UnifiedDiffView';
import type { ProposalResponse } from '@/features/propose/api';

import {
  createModerationApiClient,
  type ProposalApprovalResponse,
  type ProposalDiffResponse,
} from './api';
import { hasModeratorScope } from './permissions';

export type ModerationDashboardProps = {
  selectedProposalID?: string | null;
  onLogin?: () => void;
  onRegister?: () => void;
  onSelectProposal?: (proposalID: string | null) => void;
};

type DecisionMode = 'approve' | 'reject';

type DecisionNotice = {
  tone: 'success';
  message: string;
};

export function ModerationDashboard({
  selectedProposalID,
  onLogin,
  onRegister,
  onSelectProposal,
}: ModerationDashboardProps) {
  const auth = useAuthContext();
  const canModerate = hasModeratorScope(auth.account);
  const api = useMemo(() => createModerationApiClient(() => auth.token), [auth.token]);
  const [proposals, setProposals] = useState<ProposalResponse[]>([]);
  const [nextCursor, setNextCursor] = useState<string | null>(null);
  const [diff, setDiff] = useState<ProposalDiffResponse | null>(null);
  const [listError, setListError] = useState<string | null>(null);
  const [diffError, setDiffError] = useState<string | null>(null);
  const [decisionError, setDecisionError] = useState<string | null>(null);
  const [decisionNotice, setDecisionNotice] = useState<DecisionNotice | null>(null);
  const [isLoadingList, setIsLoadingList] = useState(false);
  const [isLoadingMore, setIsLoadingMore] = useState(false);
  const [isLoadingDiff, setIsLoadingDiff] = useState(false);
  const [decisionMode, setDecisionMode] = useState<DecisionMode | null>(null);

  const activeProposalID = selectedProposalID ?? proposals[0]?.id ?? null;
  const activeProposal = proposals.find((proposal) => proposal.id === activeProposalID) ?? null;

  useEffect(() => {
    if (!canModerate) {
      setProposals([]);
      setNextCursor(null);
      setListError(null);
      setDiff(null);
      return;
    }

    let cancelled = false;

    async function loadPendingProposals() {
      setIsLoadingList(true);
      setListError(null);

      try {
        const result = await api.listPendingProposals({ limit: LIMITS.proposalLimit });

        if (cancelled) {
          return;
        }

        setProposals(result.proposals);
        setNextCursor(result.next_cursor ?? null);
      } catch (error) {
        if (!cancelled) {
          if (isUnauthorizedError(error)) {
            auth.onUnauthorized();
            return;
          }

          setListError(errorMessage(error, 'Не удалось загрузить очередь модерации.'));
        }
      } finally {
        if (!cancelled) {
          setIsLoadingList(false);
        }
      }
    }

    void loadPendingProposals();

    return () => {
      cancelled = true;
    };
  }, [api, canModerate, auth.onUnauthorized]);

  useEffect(() => {
    if (!canModerate || !activeProposalID) {
      setDiff(null);
      setDiffError(null);
      setIsLoadingDiff(false);
      return;
    }

    let cancelled = false;

    async function loadDiff() {
      setDiff(null);
      setDiffError(null);
      setIsLoadingDiff(true);

      try {
        const result = await api.getProposalDiff(activeProposalID);

        if (!cancelled) {
          setDiff(result);
        }
      } catch (error) {
        if (!cancelled) {
          if (isUnauthorizedError(error)) {
            auth.onUnauthorized();
            return;
          }

          setDiffError(errorMessage(error, 'Не удалось загрузить diff предложения.'));
        }
      } finally {
        if (!cancelled) {
          setIsLoadingDiff(false);
        }
      }
    }

    void loadDiff();

    return () => {
      cancelled = true;
    };
  }, [activeProposalID, api, canModerate, auth.onUnauthorized]);

  async function loadMore() {
    if (!nextCursor || isLoadingMore) {
      return;
    }

    setIsLoadingMore(true);
    setListError(null);

    try {
      const result = await api.listPendingProposals({
        limit: LIMITS.proposalLimit,
        cursor: nextCursor,
      });

      setProposals((current) => appendUniqueProposals(current, result.proposals));
      setNextCursor(result.next_cursor ?? null);
    } catch (error) {
      if (isUnauthorizedError(error)) {
        auth.onUnauthorized();
        return;
      }

      setListError(errorMessage(error, 'Не удалось загрузить следующую страницу.'));
    } finally {
      setIsLoadingMore(false);
    }
  }

  async function decide(mode: DecisionMode) {
    if (!activeProposalID || decisionMode) {
      return;
    }

    const actionLabel = mode === 'approve' ? 'одобрить' : 'отклонить';
    const confirmed = window.confirm(
      `Подтвердите: ${actionLabel} предложение "${proposalLabel(activeProposal, activeProposalID)}"?`,
    );

    if (!confirmed) {
      return;
    }

    const nextProposalID = nextProposalAfter(proposals, activeProposalID);

    setDecisionMode(mode);
    setDecisionError(null);
    setDecisionNotice(null);

    try {
      if (mode === 'approve') {
        const result = await api.approveProposal(activeProposalID);
        setDecisionNotice({
          tone: 'success',
          message: approvalMessage(result),
        });
      } else {
        const result = await api.rejectProposal(activeProposalID);
        setDecisionNotice({
          tone: 'success',
          message: `Отклонено: ${proposalLabel(result, result.id)}.`,
        });
      }

      setProposals((current) => current.filter((proposal) => proposal.id !== activeProposalID));
      onSelectProposal?.(nextProposalID);
    } catch (error) {
      if (isUnauthorizedError(error)) {
        setDecisionError('Сессия истекла. Войдите снова.');
        auth.onUnauthorized();
        return;
      }

      setDecisionError(errorMessage(error, 'Не удалось сохранить решение.'));
    } finally {
      setDecisionMode(null);
    }
  }

  if (!auth.isAuthenticated) {
    return (
      <section className="moderation-workspace" aria-labelledby="moderation-title">
        <ModerationHeader />
        <div className="auth-required">
          <strong>Нужен вход модератора.</strong>
          <span>Очередь предложений открыта только редакционной роли.</span>
          <div className="form-actions">
            <button className="primary-action" type="button" onClick={onLogin}>
              Войти
            </button>
            <button className="text-action" type="button" onClick={onRegister}>
              Регистрация
            </button>
          </div>
        </div>
      </section>
    );
  }

  if (!canModerate) {
    return (
      <section className="moderation-workspace" aria-labelledby="moderation-title">
        <ModerationHeader />
        <div className="auth-required" data-testid="moderation-forbidden">
          <strong>Нет доступа к модерации.</strong>
          <span>Требуется роль moderator, superadmin или scope wiki moderation.</span>
        </div>
      </section>
    );
  }

  return (
    <section className="moderation-workspace" aria-labelledby="moderation-title">
      <ModerationHeader
        action={
          <button type="button" onClick={() => onSelectProposal?.(null)}>
            Очередь
          </button>
        }
      />

      {decisionNotice ? (
        <div className={`decision-notice is-${decisionNotice.tone}`} data-testid="decision-outcome">
          {decisionNotice.message}
        </div>
      ) : null}

      <div className="moderation-layout">
        <aside className="moderation-queue" aria-label="Очередь предложений">
          <div className="moderation-queue-header">
            <h2>Pending</h2>
            <span>{proposals.length}</span>
          </div>

          {listError ? <div className="form-error">{listError}</div> : null}

          {isLoadingList && proposals.length === 0 ? (
            <div className="empty-note">Загрузка очереди.</div>
          ) : null}

          {!isLoadingList && proposals.length === 0 ? (
            <div className="empty-note">Нет предложений на модерацию.</div>
          ) : null}

          {proposals.length > 0 ? (
            <ul className="moderation-queue-list">
              {proposals.map((proposal) => (
                <li key={proposal.id}>
                  <button
                    className={`moderation-queue-item${
                      proposal.id === activeProposalID ? ' is-active' : ''
                    }`}
                    type="button"
                    onClick={() => onSelectProposal?.(proposal.id)}
                  >
                    <span>{proposalKindLabel(proposal)}</span>
                    <strong>{proposalLabel(proposal, proposal.id)}</strong>
                    <small>{proposalMeta(proposal)}</small>
                  </button>
                </li>
              ))}
            </ul>
          ) : null}

          {nextCursor ? (
            <button
              className="text-action moderation-load-more"
              type="button"
              disabled={isLoadingMore}
              onClick={() => void loadMore()}
            >
              {isLoadingMore ? 'Загрузка' : 'Еще'}
            </button>
          ) : null}
        </aside>

        <section className="moderation-review" aria-labelledby="moderation-review-title">
          {!activeProposalID ? (
            <div className="empty-note">Выберите предложение из очереди.</div>
          ) : (
            <>
              <header className="moderation-review-header">
                <div>
                  <p>{activeProposal ? proposalKindLabel(activeProposal) : 'Proposal'}</p>
                  <h2 id="moderation-review-title">
                    {proposalLabel(activeProposal, activeProposalID)}
                  </h2>
                  <div className="moderation-review-meta">
                    <span>{activeProposalID}</span>
                    {activeProposal?.language ? (
                      <span title="Язык контента">{activeProposal.language}</span>
                    ) : null}
                    {activeProposal?.translation_group ? (
                      <span title="Группа переводов">{activeProposal.translation_group}</span>
                    ) : null}
                    {activeProposal?.base_revision ? (
                      <span>{activeProposal.base_revision}</span>
                    ) : null}
                    {activeProposal?.status ? <span>{activeProposal.status}</span> : null}
                  </div>
                </div>

                <div className="moderation-review-actions">
                  <button
                    className="primary-action"
                    type="button"
                    disabled={Boolean(decisionMode)}
                    onClick={() => void decide('approve')}
                  >
                    {decisionMode === 'approve' ? 'Публикуем' : 'Одобрить'}
                  </button>
                  <button
                    className="danger-action"
                    type="button"
                    disabled={Boolean(decisionMode)}
                    onClick={() => void decide('reject')}
                  >
                    {decisionMode === 'reject' ? 'Отклоняем' : 'Отклонить'}
                  </button>
                </div>
              </header>

              {decisionError ? <div className="form-error">{decisionError}</div> : null}
              {diffError ? <div className="form-error">{diffError}</div> : null}
              {isLoadingDiff ? <div className="empty-note">Загрузка diff.</div> : null}
              {diff ? <UnifiedDiffView hunks={diff.hunks} /> : null}
            </>
          )}
        </section>
      </div>
    </section>
  );
}

function ModerationHeader({ action }: { action?: ReactNode }) {
  return (
    <header className="editor-header moderation-header">
      <div>
        <p>Moderation</p>
        <h1 id="moderation-title">Очередь предложений</h1>
      </div>

      {action ? <div className="editor-header-actions">{action}</div> : null}
    </header>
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

function appendUniqueProposals(
  current: ProposalResponse[],
  incoming: ProposalResponse[],
): ProposalResponse[] {
  const seen = new Set(current.map((proposal) => proposal.id));
  const next = [...current];

  for (const proposal of incoming) {
    if (seen.has(proposal.id)) {
      continue;
    }

    seen.add(proposal.id);
    next.push(proposal);
  }

  return next;
}

function nextProposalAfter(proposals: ProposalResponse[], activeProposalID: string): string | null {
  const index = proposals.findIndex((proposal) => proposal.id === activeProposalID);

  if (index < 0) {
    return proposals[0]?.id ?? null;
  }

  return proposals[index + 1]?.id ?? proposals[index - 1]?.id ?? null;
}

function proposalLabel(proposal: ProposalResponse | null | undefined, fallback: string): string {
  if (!proposal) {
    return fallback;
  }

  if (proposal.kind === 'new') {
    return proposal.title || proposal.slug || fallback;
  }

  return proposal.summary || proposal.page_id || fallback;
}

function proposalKindLabel(proposal: ProposalResponse): string {
  return proposal.kind === 'new' ? 'New page' : 'Edit';
}

function proposalMeta(proposal: ProposalResponse): string {
  const target = proposal.kind === 'new' ? proposal.slug || proposal.title : proposal.page_id;
  const lang = proposal.language;
  const createdAt = formatDate(proposal.created_at);

  return [target, lang, createdAt].filter(Boolean).join(' · ');
}

function approvalMessage(result: ProposalApprovalResponse): string {
  const label = proposalLabel(result.proposal, result.proposal.id);
  const revision = result.revision.id ? ` Ревизия ${result.revision.id}.` : '';

  return `Одобрено: ${label}.${revision}`;
}

function formatDate(value: string): string {
  if (!value) {
    return '';
  }

  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat('ru-RU', {
    day: '2-digit',
    month: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date);
}

function errorMessage(error: unknown, fallback: string): string {
  if (error instanceof Error && error.message) {
    return error.message;
  }

  return fallback;
}
