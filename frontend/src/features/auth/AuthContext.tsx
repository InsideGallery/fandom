import { createContext, type ReactNode, useCallback, useContext, useMemo, useState } from 'react';

import type { AccountResponse } from './api';
import { createAuthApiClient } from './api';

const tokenStorageKey = 'ackordion_auth_token';
const accountStorageKey = 'ackordion_auth_account';

type StoredAuth = {
  token: string | null;
  account: AccountResponse | null;
};

export type AuthContextValue = StoredAuth & {
  isAuthenticated: boolean;
  login(email: string, password: string): Promise<AccountResponse>;
  register(email: string, password: string, confirmPassword: string): Promise<AccountResponse>;
  changePassword(currentPassword: string, newPassword: string): Promise<AccountResponse>;
  logout(): void;
};

const AuthContext = createContext<AuthContextValue | null>(null);
const authClient = createAuthApiClient();

export function AuthProvider({ children }: { children: ReactNode }) {
  const [auth, setAuth] = useState<StoredAuth>(() => loadStoredAuth());

  const persistAuth = useCallback((token: string, account: AccountResponse) => {
    writeStoredAuth(token, account);
    setAuth({ token, account });
  }, []);

  const login = useCallback(
    async (email: string, password: string) => {
      const result = await authClient.login({ email, password });
      persistAuth(result.token, result.account);

      return result.account;
    },
    [persistAuth],
  );

  const register = useCallback(
    async (email: string, password: string, confirmPassword: string) => {
      await authClient.register({ email, password, confirm_password: confirmPassword });

      return login(email, password);
    },
    [login],
  );

  const changePassword = useCallback(
    async (currentPassword: string, newPassword: string) => {
      if (!auth.token) {
        throw new Error('Требуется вход.');
      }

      const account = await authClient.changePassword(auth.token, {
        current_password: currentPassword,
        new_password: newPassword,
      });

      persistAuth(auth.token, account);

      return account;
    },
    [auth.token, persistAuth],
  );

  const logout = useCallback(() => {
    clearStoredAuth();
    setAuth({ token: null, account: null });
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      token: auth.token,
      account: auth.account,
      isAuthenticated: Boolean(auth.token && auth.account),
      login,
      register,
      changePassword,
      logout,
    }),
    [auth, login, register, changePassword, logout],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuthContext(): AuthContextValue {
  const context = useContext(AuthContext);

  if (!context) {
    throw new Error('useAuthContext must be used within AuthProvider');
  }

  return context;
}

function loadStoredAuth(): StoredAuth {
  if (typeof localStorage === 'undefined') {
    return { token: null, account: null };
  }

  try {
    const token = localStorage.getItem(tokenStorageKey);
    const rawAccount = localStorage.getItem(accountStorageKey);
    const account = rawAccount ? (JSON.parse(rawAccount) as AccountResponse) : null;

    return { token, account };
  } catch {
    return { token: null, account: null };
  }
}

function writeStoredAuth(token: string, account: AccountResponse) {
  if (typeof localStorage === 'undefined') {
    return;
  }

  localStorage.setItem(tokenStorageKey, token);
  localStorage.setItem(accountStorageKey, JSON.stringify(account));
}

function clearStoredAuth() {
  if (typeof localStorage === 'undefined') {
    return;
  }

  localStorage.removeItem(tokenStorageKey);
  localStorage.removeItem(accountStorageKey);
}
