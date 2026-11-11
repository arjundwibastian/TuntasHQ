import { useEffect, useState } from 'react';
export type Resource<T> =
  | { key: string; state: 'loading' }
  | { key: string; state: 'ready'; data: T }
  | { key: string; state: 'error'; error: unknown };
export function useResource<T>(
  key: string,
  load: (signal: AbortSignal) => Promise<T>,
): Resource<T> {
  const [result, setResult] = useState<Resource<T>>({ key, state: 'loading' });
  useEffect(() => {
    const abort = new AbortController();
    let current = true;
    setResult({ key, state: 'loading' });
    void load(abort.signal)
      .then((data) => {
        if (current) setResult({ key, state: 'ready', data });
      })
      .catch((error: unknown) => {
        if (current) setResult({ key, state: 'error', error });
      });
    return () => {
      current = false;
      abort.abort();
    };
  }, [key, load]);
  // Do not flash results from the previous URL before the effect starts.
  return result.key === key ? result : { key, state: 'loading' };
}
