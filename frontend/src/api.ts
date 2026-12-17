export type Status = 'open' | 'in_progress' | 'resolved';
export type Account = { id: string; username: string; department_name: string };
export type Ticket = {
  id: string;
  reference: string;
  department_name: string;
  problem: string;
  location: string;
  status: Status;
  source: 'web' | 'whatsapp';
  created_at: string;
  updated_at: string;
  resolved_at: string | null;
};
export type TicketFields = Pick<Ticket, 'problem' | 'location'>;
type AdminTicket = Ticket & { reporter_id: string | null };
export type TicketAction = {
  id: string;
  kind: 'ordinary' | 'final';
  details: string;
  created_at: string;
};
export type AdminTicketDetail = AdminTicket & { actions: TicketAction[] };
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

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  headers.set('Accept', 'application/json');
  headers.set('X-TuntasHQ-Request', '1');
  if (options.body) headers.set('Content-Type', 'application/json');
  const response = await fetch(`/api${path}`, {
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
function portalRequest<T>(path: string, options?: RequestInit) {
  return request<T>(`/portal${path}`, options);
}
function adminRequest<T>(token: string, path: string, options: RequestInit = {}) {
  return request<T>(path, { ...options, headers: { Authorization: `Bearer ${token}` } });
}

export function unauthorized(error: unknown) {
  return error instanceof ApiError && error.status === 401;
}

export const portal = {
  async login(username: string, password: string) {
    return (
      await portalRequest<Resource<Account>>('/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username, password }),
      })
    ).data;
  },
  async me(signal?: AbortSignal) {
    return (await portalRequest<Resource<Account>>('/auth/me', { signal })).data;
  },
  logout() {
    return portalRequest<void>('/auth/logout', { method: 'POST' });
  },
  tickets(query: string, signal: AbortSignal) {
    return portalRequest<TicketPage>(`/tickets?${query}`, { signal });
  },
  async ticket(id: string, signal: AbortSignal) {
    return (await portalRequest<Resource<Ticket>>(`/tickets/${encodeURIComponent(id)}`, { signal }))
      .data;
  },
  async submit(fields: TicketFields, key: string) {
    return (
      await portalRequest<Resource<Ticket>>('/tickets', {
        method: 'POST',
        headers: { 'Idempotency-Key': key },
        body: JSON.stringify(fields),
      })
    ).data;
  },
};

export const admin = {
  async login(username: string, password: string) {
    return (
      await request<Resource<{ token: string; expires_at: string }>>('/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username, password }),
      })
    ).data;
  },
  logout(token: string) {
    return adminRequest<void>(token, '/auth/logout', { method: 'POST' });
  },
  tickets(token: string, page: string, signal: AbortSignal) {
    return adminRequest<{ data: AdminTicket[]; meta: { page: number; has_more: boolean } }>(
      token,
      `/tickets?page=${encodeURIComponent(page)}&limit=12`,
      { signal },
    );
  },
  async ticket(token: string, id: string, signal: AbortSignal) {
    return (await adminRequest<Resource<AdminTicketDetail>>(token, ticketPath(id), { signal }))
      .data;
  },
  update(token: string, id: string, fields: Partial<TicketFields>) {
    return adminRequest<Resource<AdminTicket>>(token, ticketPath(id), {
      method: 'PATCH',
      body: JSON.stringify(fields),
    });
  },
  remove(token: string, id: string) {
    return adminRequest<void>(token, ticketPath(id), { method: 'DELETE' });
  },
  addAction(token: string, id: string, details: string, resolve: boolean) {
    return adminRequest<Resource<TicketAction>>(
      token,
      `${ticketPath(id)}/${resolve ? 'resolve' : 'actions'}`,
      { method: 'POST', body: JSON.stringify({ details }) },
    );
  },
  action(token: string, id: string, actionID: string, details?: string) {
    const path = `${ticketPath(id)}/actions/${encodeURIComponent(actionID)}`;
    if (details === undefined) return adminRequest<void>(token, path, { method: 'DELETE' });
    return adminRequest<Resource<TicketAction>>(token, path, {
      method: 'PATCH',
      body: JSON.stringify({ details }),
    });
  },
};

function ticketPath(id: string) {
  return `/tickets/${encodeURIComponent(id)}`;
}
