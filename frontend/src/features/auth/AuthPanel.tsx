import type { AccountResponse } from './api';

export type SidebarPendingProposal = {
  id: string;
  label: string;
  status: string;
};

export type AuthPanelProps = {
  account?: AccountResponse | null;
  canModerate?: boolean;
  pendingProposals?: SidebarPendingProposal[];
  variant?: 'sidebar' | 'bar';
  onLogin: () => void;
  onLogout: () => void;
  onModeration?: () => void;
  onPasswordChange?: () => void;
  onPropose: () => void;
  onRegister: () => void;
};

export function AuthPanel({
  account,
  canModerate = false,
  pendingProposals = [],
  variant = 'sidebar',
  onLogin,
  onLogout,
  onModeration,
  onPasswordChange,
  onPropose,
  onRegister,
}: AuthPanelProps) {
  const className = variant === 'bar' ? 'sidebar-auth sidebar-auth--bar' : 'sidebar-auth';

  if (!account) {
    return (
      <section className={className} aria-label="Участник">
        {variant === 'sidebar' ? (
          <div className="sidebar-auth-copy">
            <strong>Участник</strong>
            <span>Войдите, чтобы предложить правку.</span>
          </div>
        ) : null}
        <div className="sidebar-auth-actions">
          <button type="button" onClick={onLogin}>
            Войти
          </button>
          <button type="button" onClick={onRegister}>
            Регистрация
          </button>
        </div>
      </section>
    );
  }

  return (
    <section className={className} aria-label="Участник">
      <div className="sidebar-auth-copy">
        <strong>{account.email}</strong>
        {variant === 'sidebar' ? <span>{account.role_id}</span> : null}
      </div>

      <div className="sidebar-auth-actions">
        {canModerate && onModeration ? (
          <button type="button" onClick={onModeration}>
            Модерация
          </button>
        ) : null}
        <button type="button" onClick={onPropose}>
          Предложить правку
        </button>
        {onPasswordChange ? (
          <button type="button" onClick={onPasswordChange}>
            Пароль
          </button>
        ) : null}
        <button type="button" onClick={onLogout}>
          Выйти
        </button>
      </div>

      {variant === 'sidebar' && pendingProposals.length > 0 ? (
        <div className="pending-summary" data-testid="pending-summary">
          <span>{pendingProposals.length} ожидает модерации</span>
          <ul>
            {pendingProposals.slice(0, 3).map((proposal) => (
              <li key={proposal.id}>{proposal.label}</li>
            ))}
          </ul>
        </div>
      ) : null}
    </section>
  );
}
