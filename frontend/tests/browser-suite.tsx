// Presentation fixtures only. PostgreSQL/API integration is tested separately in tests/integration/portal.test.ts.
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter, useLocation } from 'react-router';
import { App } from '../src/app/App';
import { AuthProvider } from '../src/auth/AuthProvider';
import { type TicketPage, type Ticket } from '../src/tickets/types';
import '../src/styles.css';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
const account = { id: 'reporter-one', username: 'akademik', department_name: 'Akademik' };
const ticket: Ticket = {
  id: 'e5529d13-0731-4567-8320-bd2135a158b1',
  reference: 'THQ-00000001',
  department_name: 'Akademik',
  problem: 'Printer tidak mencetak.\nLampu indikator berkedip.',
  location: 'Gedung A\nRuang akademik',
  status: 'in_progress',
  created_at: '2026-11-11T02:30:00Z',
  updated_at: '2026-11-11T03:30:00Z',
  resolved_at: null,
};
const pageData: TicketPage = {
  data: [ticket],
  total: 24,
  page: 1,
  limit: 12,
  departments: ['Akademik', 'Perpustakaan', 'Arsip historis'],
};
const host = document.getElementById('test-app')!;
const output = document.getElementById('test-results')!;
let root: Root | undefined;
let authenticated = true;
let history: (url: URL) => Response | Promise<Response> = () => Response.json(pageData);
let detail: () => Response | Promise<Response> = () => Response.json(ticket);
let login: () => Response | Promise<Response> = () => {
  authenticated = true;
  return Response.json(account);
};
let logout: () => Response | Promise<Response> = () => {
  authenticated = false;
  return new Response(null, { status: 204 });
};
const requests: URL[] = [];
globalThis.fetch = async (input, init) => {
  const url = new URL(
    typeof input === 'string' ? input : input instanceof URL ? input.href : input.url,
    window.location.origin,
  );
  requests.push(url);
  if (url.pathname.endsWith('/auth/me'))
    return Response.json(authenticated ? account : { error: {} }, {
      status: authenticated ? 200 : 401,
    });
  if (url.pathname.endsWith('/auth/login')) return login();
  if (url.pathname.endsWith('/auth/logout')) return logout();
  if (url.pathname.endsWith('/tickets')) return history(url);
  if (url.pathname.includes('/tickets/')) return detail();
  throw new Error(`Unexpected fixture request: ${url.pathname} ${init?.method ?? 'GET'}`);
};
function Probe() {
  const location = useLocation();
  return (
    <output className="sr-only" data-testid="route">
      {location.pathname + location.search}
    </output>
  );
}
const settle = async () => {
  await act(async () => {
    await new Promise((resolve) => {
      setTimeout(resolve, 0);
    });
  });
};
function assert(value: unknown, message: string): asserts value {
  if (!value) throw new Error(message);
}
function button(text: string): HTMLButtonElement {
  const value = [...host.querySelectorAll('button')].find(
    (element) => element.textContent?.trim() === text,
  );
  assert(value, `Missing button: ${text}`);
  return value;
}
async function click(element: Element) {
  await act(async () => {
    element.dispatchEvent(new MouseEvent('click', { bubbles: true }));
  });
  await settle();
}
async function select(id: string, value: string) {
  const field = host.querySelector<HTMLSelectElement>(`#${id}`);
  assert(field, `Missing ${id}`);
  await act(async () => {
    field.value = value;
    field.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await settle();
}
async function mount(path = '/tickets', signedIn = true) {
  if (root)
    await act(async () => {
      root?.unmount();
    });
  authenticated = signedIn;
  requests.length = 0;
  root = createRoot(host);
  await act(async () => {
    root?.render(
      <MemoryRouter initialEntries={[path]}>
        <AuthProvider>
          <App />
          <Probe />
        </AuthProvider>
      </MemoryRouter>,
    );
  });
  await settle();
}
const route = () => host.querySelector('[data-testid="route"]')?.textContent ?? '';
function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}
const results: string[] = [];
async function check(name: string, run: () => Promise<void>) {
  try {
    await run();
    results.push(`PASS ${name}`);
  } catch (error) {
    results.push(`FAIL ${name}: ${error instanceof Error ? error.message : String(error)}`);
  }
}

await check(
  'direct protected link returns after login; password visibility and duplicate submission',
  async () => {
    const pending = deferred<Response>();
    let calls = 0;
    login = () => {
      calls++;
      return pending.promise;
    };
    await mount(`/tickets/${ticket.id}?status=in_progress`, false);
    assert(route() === '/login', 'Must redirect to sign-in');
    const username = host.querySelector<HTMLInputElement>('#username')!;
    const password = host.querySelector<HTMLInputElement>('#password')!;
    username.value = 'akademik';
    password.value = 'synthetic-password';
    await click(button('Lihat'));
    assert(password.type === 'text', 'Password reveal failed');
    await click(button('Sembunyikan'));
    assert(password.getAttribute('type') === 'password', 'Password conceal failed');
    await act(async () => {
      for (let index = 0; index < 2; index++)
        host
          .querySelector('form')!
          .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    });
    assert(calls === 1, 'Duplicate login sent');
    assert(button('Sedang masuk…').disabled, 'Submit must be disabled');
    authenticated = true;
    await act(async () => {
      pending.resolve(Response.json(account));
    });
    await settle();
    assert(
      route().includes(ticket.id) && route().includes('status=in_progress'),
      'Intended URL lost',
    );
    assert(
      host.querySelector('.original-text')?.textContent === ticket.problem,
      'Original line breaks lost',
    );
  },
);
await check('invalid credentials show a generic accessible error', async () => {
  login = () => Response.json({ error: {} }, { status: 401 });
  await mount('/login', false);
  host.querySelector<HTMLInputElement>('#username')!.value = 'invalid';
  host.querySelector<HTMLInputElement>('#password')!.value = 'wrong';
  await act(async () => {
    host
      .querySelector('form')!
      .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  });
  await settle();
  assert(
    host.querySelector('[role="alert"]')?.textContent === 'Username atau kata sandi tidak valid.',
    'Missing generic error',
  );
});
await check(
  'server filters reset page; historical options and pagination are available',
  async () => {
    history = () => Response.json(pageData);
    await mount('/tickets?page=2');
    assert(host.textContent?.includes('Arsip historis'), 'Options must come from server');
    await select('status-filter', 'resolved');
    assert(!route().includes('page=2'), 'Page not reset');
    assert(route().includes('status=resolved'), 'Filter missing from URL');
    const last = requests.filter((url) => url.pathname.endsWith('/tickets')).at(-1);
    assert(
      last?.searchParams.get('status') === 'resolved' && last.searchParams.get('page') === '1',
      'Server filter/page not sent',
    );
    await select('department-filter', 'Arsip historis');
    assert(route().includes('department=Arsip+historis'), 'Historical label not preserved');
    await click(button('Berikutnya'));
    assert(route().includes('page=2'), 'Pagination URL missing');
  },
);
await check(
  'stale responses cannot overwrite newer filter results even if transport ignores abort',
  async () => {
    const old = deferred<Response>();
    const fresh = deferred<Response>();
    history = (url) =>
      url.searchParams.get('status') === 'open'
        ? old.promise
        : url.searchParams.get('status') === 'resolved'
          ? fresh.promise
          : Response.json(pageData);
    await mount();
    await select('status-filter', 'open');
    assert(host.textContent?.includes('Memuat tiket'), 'Missing loading state');
    await select('status-filter', 'resolved');
    await act(async () => {
      fresh.resolve(Response.json({ ...pageData, data: [{ ...ticket, reference: 'THQ-NEW' }] }));
    });
    await settle();
    await act(async () => {
      old.resolve(Response.json({ ...pageData, data: [{ ...ticket, reference: 'THQ-OLD' }] }));
    });
    await settle();
    assert(
      host.textContent?.includes('THQ-NEW') && !host.textContent?.includes('THQ-OLD'),
      'Stale response replaced current results',
    );
  },
);
await check('empty history, no results, network failure and retry are distinct', async () => {
  history = () => Response.json({ ...pageData, total: 0, data: [] });
  await mount();
  assert(host.textContent?.includes('Belum ada riwayat tiket.'), 'Missing empty history');
  await mount('/tickets?q=missing');
  assert(host.textContent?.includes('Tidak ada tiket yang sesuai.'), 'Missing no results');
  history = () => new Response(null, { status: 503 });
  await mount();
  assert(host.querySelector('[role="alert"]'), 'Missing request error');
  history = () => Response.json(pageData);
  await click(button('Coba lagi'));
  assert(host.textContent?.includes(ticket.reference), 'Retry failed');
});
await check('missing ticket is recoverable and detail close retains filters', async () => {
  detail = () => new Response(null, { status: 404 });
  await mount(`/tickets/${ticket.id}?department=Akademik`);
  assert(host.textContent?.includes('Tiket tidak ditemukan.'), 'Missing not-found state');
  const close = host.querySelector('[aria-label="Tutup detail, kembali ke riwayat"]');
  assert(close, 'Missing close link');
  await click(close);
  assert(route() === '/tickets?department=Akademik', 'Close dropped filter');
  detail = () => Response.json(ticket);
});
await check('expired sessions clear protected content and require sign-in', async () => {
  history = () => new Response(null, { status: 401 });
  await mount();
  assert(route() === '/login', 'Expiry did not redirect');
  assert(host.textContent?.includes('Sesi Anda berakhir.'), 'Missing session-expired announcement');
  assert(!host.querySelector('.history-list'), 'Protected content remains');
});
await check('logout error supports retry; successful logout clears protected state', async () => {
  history = () => Response.json(pageData);
  logout = () => new Response(null, { status: 503 });
  await mount();
  await click(button('Keluar'));
  assert(host.textContent?.includes('Belum dapat keluar.'), 'Missing logout error');
  logout = () => {
    authenticated = false;
    return new Response(null, { status: 204 });
  };
  await click(button('Keluar'));
  assert(
    route() === '/login' && !host.querySelector('.history-list'),
    'Logout retained protected data',
  );
});

const failed = results.some((line) => line.startsWith('FAIL'));
if (root)
  await act(async () => {
    root?.unmount();
  });
output.dataset.result = failed ? 'failed' : 'passed';
output.textContent = `${failed ? 'FAILED' : 'PASSED'}: ${results.filter((line) => line.startsWith('PASS')).length}/${results.length} browser fixture checks`;
const report = document.createElement('pre');
report.textContent = results.join('\n');
output.after(report);
// Keep a realistic read-only preview beneath the results for desktop/mobile visual inspection.
if (!failed) {
  history = () =>
    Response.json({
      ...pageData,
      data: [
        ticket,
        {
          ...ticket,
          id: 'e5529d13-0731-4567-8320-bd2135a158b2',
          reference: 'THQ-00000002',
          department_name: 'Perpustakaan',
          problem: 'Koneksi WiFi terputus',
          location: 'Gedung B, lantai 2',
          status: 'open',
        },
      ],
      total: 2,
    });
  await mount(`/tickets/${ticket.id}`);
}
