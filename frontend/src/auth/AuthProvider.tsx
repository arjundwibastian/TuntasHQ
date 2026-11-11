import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { ApiError, request, sessionExpiredEvent } from '../api/client';
export interface Account {
  id: string;
  username: string;
  department_name: string;
}
interface Auth {
  account: Account | null;
  state: 'loading' | 'ready' | 'error';
  expired: boolean;
  login: (username: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  retry: () => void;
}
const AuthContext = createContext<Auth | null>(null);
export function AuthProvider({ children }: { children: ReactNode }) {
  const [account, setAccount] = useState<Account | null>(null);
  const [state, setState] = useState<Auth['state']>('loading');
  const [expired, setExpired] = useState(false);
  const [retryCount, setRetryCount] = useState(0);
  const generation = useRef(0);
  useEffect(() => {
    const abort = new AbortController();
    const version = ++generation.current;
    setState('loading');
    void request<Account>('/auth/me', { signal: abort.signal }, true)
      .then((value) => {
        if (!abort.signal.aborted && version === generation.current) {
          setAccount(value);
          setState('ready');
        }
      })
      .catch((error: unknown) => {
        if (abort.signal.aborted || version !== generation.current) return;
        setAccount(null);
        setState(error instanceof ApiError && error.status === 401 ? 'ready' : 'error');
      });
    return () => {
      abort.abort();
    };
  }, [retryCount]);
  useEffect(() => {
    const expire = () => {
      generation.current++;
      setAccount(null);
      setState('ready');
      setExpired(true);
    };
    window.addEventListener(sessionExpiredEvent, expire);
    return () => {
      window.removeEventListener(sessionExpiredEvent, expire);
    };
  }, []);
  // Recheck when returning to a previously open tab. Every data request is also authorized server-side.
  useEffect(() => {
    if (!account) return;
    const abort = new AbortController();
    const check = () => {
      void request<Account>('/auth/me', { signal: abort.signal }).catch(() => {
        /* Data reads provide network retry UI. */
      });
    };
    window.addEventListener('focus', check);
    return () => {
      abort.abort();
      window.removeEventListener('focus', check);
    };
  }, [account]);
  const login = async (username: string, password: string) => {
    const value = await request<Account>(
      '/auth/login',
      { method: 'POST', body: JSON.stringify({ username, password }) },
      true,
    );
    generation.current++;
    setAccount(value);
    setState('ready');
    setExpired(false);
  };
  const logout = async () => {
    await request<void>('/auth/logout', { method: 'POST' });
    generation.current++;
    setAccount(null);
    setExpired(false);
  };
  return (
    <AuthContext.Provider
      value={{
        account,
        state,
        expired,
        login,
        logout,
        retry: () => {
          setRetryCount((value) => value + 1);
        },
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}
export function useAuth(): Auth {
  const context = useContext(AuthContext);
  if (!context) throw new Error('Authentication provider missing');
  return context;
}
