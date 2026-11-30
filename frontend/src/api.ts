export type Status = 'open' | 'in_progress' | 'resolved';
export type Account = { id: string; username: string; department_name: string };
export type Ticket = {
  id: string;
  reference: string;
  department_name: string;
  problem: string;
  location: string;
  status: Status;
  created_at: string;
  updated_at: string;
  resolved_at: string | null;
};
export type TicketPage = {
  data: Ticket[];
  meta: { page: number; limit: number; total: number; has_more: boolean; departments: string[] };
};
type Resource<T> = { data: T };

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
  ) {
    super(code);
    this.name = 'ApiError';
  }
}

export async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  headers.set('Accept', 'application/json');
  headers.set('X-TuntasHQ-Request', '1');
  if (options.body) headers.set('Content-Type', 'application/json');
  const response = await fetch(`/api/portal${path}`, {
    ...options,
    headers,
    cache: 'no-store',
    credentials: 'same-origin',
  });
  if (!response.ok) {
    const payload = (await response.json().catch(() => null)) as {
      error?: { code?: string };
    } | null;
    throw new ApiError(response.status, payload?.error?.code ?? 'request_failed');
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

export function unauthorized(error: unknown) {
  return error instanceof ApiError && error.status === 401;
}

export const portal = {
  async login(username: string, password: string) {
    return (
      await request<Resource<Account>>('/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username, password }),
      })
    ).data;
  },
  async me(signal?: AbortSignal) {
    return (await request<Resource<Account>>('/auth/me', { signal })).data;
  },
  logout() {
    return request<void>('/auth/logout', { method: 'POST' });
  },
  tickets(query: string, signal: AbortSignal) {
    return request<TicketPage>(`/tickets?${query}`, { signal });
  },
  async ticket(id: string, signal: AbortSignal) {
    return (await request<Resource<Ticket>>(`/tickets/${encodeURIComponent(id)}`, { signal })).data;
  },
};
