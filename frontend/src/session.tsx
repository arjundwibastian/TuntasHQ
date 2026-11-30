import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import type { ReactNode } from 'react';
import { portal, unauthorized } from './api';
import type { Account } from './api';

type SessionState =
  | { kind: 'loading' | 'unavailable' }
  | { kind: 'anonymous'; expired?: boolean }
  | { kind: 'active'; account: Account };

type SessionContext = {
  state: SessionState;
  login: (username: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  restore: () => void;
  expire: () => void;
};

const session = createContext<SessionContext | null>(null);

export function SessionProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<SessionState>({ kind: 'loading' });
  const revision = useRef(0);
  const check = useRef<AbortController | null>(null);

  const expire = useCallback(() => {
    revision.current++;
    check.current?.abort();
    setState({ kind: 'anonymous', expired: true });
  }, []);

  const verify = useCallback(async (background: boolean) => {
    const observed = revision.current;
    check.current?.abort();
    const controller = new AbortController();
    check.current = controller;
    if (!background) setState({ kind: 'loading' });
    try {
      const account = await portal.me(controller.signal);
      if (!controller.signal.aborted && observed === revision.current)
        setState({ kind: 'active', account });
    } catch (error) {
      if (controller.signal.aborted || observed !== revision.current) return;
      if (unauthorized(error)) {
        setState((last) => ({ kind: 'anonymous', expired: last.kind === 'active' }));
      } else if (!background) setState({ kind: 'unavailable' });
    }
  }, []);

  useEffect(() => {
    void verify(false);
    return () => check.current?.abort();
  }, [verify]);

  const active = state.kind === 'active';
  useEffect(() => {
    if (!active) return;
    const revalidate = () => {
      if (document.visibilityState === 'visible') void verify(true);
    };
    document.addEventListener('visibilitychange', revalidate);
    window.addEventListener('focus', revalidate);
    window.addEventListener('pageshow', revalidate);
    const interval = window.setInterval(revalidate, 60_000);
    return () => {
      document.removeEventListener('visibilitychange', revalidate);
      window.removeEventListener('focus', revalidate);
      window.removeEventListener('pageshow', revalidate);
      window.clearInterval(interval);
    };
  }, [active, verify]);

  const context = useMemo<SessionContext>(
    () => ({
      state,
      expire,
      restore: () => {
        void verify(false);
      },
      login: async (username, password) => {
        const current = ++revision.current;
        check.current?.abort();
        const account = await portal.login(username, password);
        if (current === revision.current) setState({ kind: 'active', account });
      },
      logout: async () => {
        await portal.logout();
        revision.current++;
        check.current?.abort();
        setState({ kind: 'anonymous' });
      },
    }),
    [expire, state, verify],
  );

  return <session.Provider value={context}>{children}</session.Provider>;
}

export function useSession() {
  const value = useContext(session);
  if (!value) throw new Error('SessionProvider is required');
  return value;
}
