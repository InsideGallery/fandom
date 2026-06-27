import { type FormEvent, useState } from 'react';

import { useAuthContext } from './AuthContext';

export type AuthPageProps = {
  onLoginLink?: () => void;
  onRegisterLink?: () => void;
  onSuccess?: () => void;
};

export type ChangePasswordPageProps = {
  onCancel?: () => void;
  onLoginLink?: () => void;
};

export function LoginPage({ onRegisterLink, onSuccess }: AuthPageProps) {
  const auth = useAuthContext();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    setIsSubmitting(true);

    try {
      await auth.login(email, password);
      onSuccess?.();
    } catch (submitError) {
      setError(errorMessage(submitError, 'Не удалось войти.'));
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <section className="auth-screen" aria-labelledby="login-title">
      <div className="auth-copy">
        <p>Contributor access</p>
        <h1 id="login-title">Вход</h1>
      </div>

      <form className="auth-form" onSubmit={handleSubmit}>
        <label>
          <span>Почта</span>
          <input
            autoComplete="email"
            name="email"
            type="email"
            value={email}
            onChange={(event) => setEmail(event.target.value)}
            required
          />
        </label>

        <label>
          <span>Пароль</span>
          <input
            autoComplete="current-password"
            name="password"
            type="password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            required
          />
        </label>

        {error ? <div className="form-error">{error}</div> : null}

        <div className="form-actions">
          <button className="primary-action" type="submit" disabled={isSubmitting}>
            {isSubmitting ? 'Входим' : 'Войти'}
          </button>
          <button className="text-action" type="button" onClick={onRegisterLink}>
            Регистрация
          </button>
        </div>
      </form>
    </section>
  );
}

export function RegisterPage({ onLoginLink, onSuccess }: AuthPageProps) {
  const auth = useAuthContext();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);

    if (password !== confirmPassword) {
      setError('Пароли не совпадают.');
      return;
    }

    setIsSubmitting(true);

    try {
      await auth.register(email, password, confirmPassword);
      onSuccess?.();
    } catch (submitError) {
      setError(errorMessage(submitError, 'Не удалось зарегистрироваться.'));
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <section className="auth-screen" aria-labelledby="register-title">
      <div className="auth-copy">
        <p>Contributor access</p>
        <h1 id="register-title">Регистрация</h1>
      </div>

      <form className="auth-form" onSubmit={handleSubmit}>
        <label>
          <span>Почта</span>
          <input
            autoComplete="email"
            name="email"
            type="email"
            value={email}
            onChange={(event) => setEmail(event.target.value)}
            required
          />
        </label>

        <label>
          <span>Пароль</span>
          <input
            autoComplete="new-password"
            minLength={8}
            name="password"
            type="password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            required
          />
        </label>

        <label>
          <span>Повторите пароль</span>
          <input
            autoComplete="new-password"
            minLength={8}
            name="confirm-password"
            type="password"
            value={confirmPassword}
            onChange={(event) => setConfirmPassword(event.target.value)}
            required
          />
        </label>

        {error ? <div className="form-error">{error}</div> : null}

        <div className="form-actions">
          <button className="primary-action" type="submit" disabled={isSubmitting}>
            {isSubmitting ? 'Создаем' : 'Создать аккаунт'}
          </button>
          <button className="text-action" type="button" onClick={onLoginLink}>
            Уже есть вход
          </button>
        </div>
      </form>
    </section>
  );
}

export function ChangePasswordPage({ onCancel, onLoginLink }: ChangePasswordPageProps) {
  const auth = useAuthContext();
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    setNotice(null);

    if (newPassword !== confirmPassword) {
      setError('Новый пароль и подтверждение не совпадают.');
      return;
    }

    setIsSubmitting(true);

    try {
      await auth.changePassword(currentPassword, newPassword);
      setCurrentPassword('');
      setNewPassword('');
      setConfirmPassword('');
      setNotice('Пароль изменен.');
    } catch (submitError) {
      setError(errorMessage(submitError, 'Не удалось изменить пароль.'));
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <section className="auth-screen" aria-labelledby="password-title">
      <div className="auth-copy">
        <p>Account security</p>
        <h1 id="password-title">Смена пароля</h1>
      </div>

      {!auth.isAuthenticated ? (
        <div className="auth-required">
          <strong>Нужен вход участника.</strong>
          <span>Пароль можно изменить только для текущего аккаунта.</span>
          <div className="form-actions">
            <button className="primary-action" type="button" onClick={onLoginLink}>
              Войти
            </button>
          </div>
        </div>
      ) : (
        <form className="auth-form" onSubmit={handleSubmit}>
          <label>
            <span>Текущий пароль</span>
            <input
              autoComplete="current-password"
              name="current-password"
              type="password"
              value={currentPassword}
              onChange={(event) => setCurrentPassword(event.target.value)}
              required
            />
          </label>

          <label>
            <span>Новый пароль</span>
            <input
              autoComplete="new-password"
              minLength={8}
              name="new-password"
              type="password"
              value={newPassword}
              onChange={(event) => setNewPassword(event.target.value)}
              required
            />
          </label>

          <label>
            <span>Повторите пароль</span>
            <input
              autoComplete="new-password"
              minLength={8}
              name="confirm-password"
              type="password"
              value={confirmPassword}
              onChange={(event) => setConfirmPassword(event.target.value)}
              required
            />
          </label>

          {error ? <div className="form-error">{error}</div> : null}
          {notice ? <div className="form-notice">{notice}</div> : null}

          <div className="form-actions">
            <button className="primary-action" type="submit" disabled={isSubmitting}>
              {isSubmitting ? 'Сохраняем' : 'Сохранить'}
            </button>
            <button className="text-action" type="button" onClick={onCancel}>
              Отмена
            </button>
          </div>
        </form>
      )}
    </section>
  );
}

function errorMessage(error: unknown, fallback: string): string {
  if (error instanceof Error && error.message) {
    return error.message;
  }

  return fallback;
}
