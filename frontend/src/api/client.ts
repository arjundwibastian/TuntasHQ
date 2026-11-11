export class ApiError extends Error {
  constructor(readonly status: number) {
    super(`Request failed: ${status}`);
  }
}
export const sessionExpiredEvent = 'tuntashq:session-expired';
export async function request<T>(
  path: string,
  init: RequestInit = {},
  anonymous = false,
): Promise<T> {
  const response = await fetch(`/api/portal${path}`, {
    ...init,
    credentials: 'same-origin',
    headers: {
      'X-TuntasHQ-Request': '1',
      ...(init.body ? { 'Content-Type': 'application/json' } : {}),
      ...init.headers,
    },
  });
  if (!response.ok) {
    if (response.status === 401 && !anonymous && !init.signal?.aborted)
      window.dispatchEvent(new Event(sessionExpiredEvent));
    throw new ApiError(response.status);
  }
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}
