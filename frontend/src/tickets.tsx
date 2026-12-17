import { useCallback, useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import {
  Link,
  NavLink,
  Navigate,
  Outlet,
  useLocation,
  useParams,
  useSearchParams,
} from 'react-router';
import { ApiError, portal, unauthorized } from './api';
import type { Account, Status, Ticket, TicketPage } from './api';
import { useSession } from './session';
import { Brand, dateLabel, Feedback, StatusBadge, statusLabel } from './ui';

export function Shell() {
  const { state, restore } = useSession();
  const location = useLocation();
  if (state.kind === 'anonymous')
    return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />;
  if (state.kind === 'loading')
    return (
      <main className="standalone">
        <Feedback title="Memeriksa sesi…" loading />
      </main>
    );
  if (state.kind === 'unavailable')
    return (
      <main className="standalone">
        <Feedback title="Sesi belum dapat diperiksa" action="Coba lagi" onAction={restore}>
          Periksa koneksi Anda.
        </Feedback>
      </main>
    );
  if (state.kind !== 'active') return null;
  return <Workspace account={state.account} />;
}

function Workspace({ account }: { account: Account }) {
  const { logout } = useSession();
  const location = useLocation();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);

  async function signOut() {
    if (busy) return;
    setError(false);
    setBusy(true);
    try {
      await logout();
    } catch {
      setError(true);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="workspace">
      <a className="skip-link" href="#content">
        Lewati ke konten
      </a>
      <aside className="sidebar">
        <Link to="/tickets" className="brand-link" aria-label="TuntasHQ, daftar laporan">
          <Brand />
        </Link>
        <nav aria-label="Navigasi portal">
          <NavLink to="/tickets/new" className="portal-nav-link">
            Buat laporan
          </NavLink>
          <NavLink
            to="/tickets"
            end={location.pathname === '/tickets/new'}
            className="portal-nav-link"
          >
            <span className="list-icon" aria-hidden="true" />
            Riwayat laporan
          </NavLink>
        </nav>
        {location.pathname !== '/tickets/new' && (
          <div className="sidebar-help">
            <span aria-hidden="true">↗</span>
            <p>
              Jika nomor Anda terdaftar, kirim <strong>/report</strong> ke bot WhatsApp untuk
              membuat laporan.
            </p>
          </div>
        )}
      </aside>
      <div className="work-area">
        <header className="topbar">
          <span className="section-name">Portal Pelapor</span>
          <div className="account">
            <div className="account-avatar" aria-hidden="true">
              {account.department_name.slice(0, 2).toUpperCase()}
            </div>
            <div className="account-name">
              <strong>{account.department_name}</strong>
              <small>{account.username}</small>
            </div>
            <button
              className="button button--neutral logout"
              type="button"
              disabled={busy}
              onClick={() => void signOut()}
            >
              {busy ? 'Keluar…' : 'Keluar'}
            </button>
          </div>
        </header>
        <main className="content" id="content">
          {error && (
            <p className="inline-message inline-message--error" role="alert">
              Belum berhasil keluar. Gunakan tombol Keluar untuk mencoba lagi.
            </p>
          )}
          <Outlet />
        </main>
      </div>
    </div>
  );
}

type Resource<T> = {
  key: string;
  run: number;
  pending: boolean;
  result?: T;
  error?: unknown;
};
export function useResource<T>(
  key: string,
  load: (signal: AbortSignal) => Promise<T>,
  expire: () => void,
) {
  const [run, setRun] = useState(0);
  const [state, setState] = useState<Resource<T>>({ key, run, pending: true });
  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal)
      .then((result) => {
        if (!controller.signal.aborted) setState({ key, run, result, pending: false });
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return;
        if (unauthorized(error)) expire();
        else setState({ key, run, error, pending: false });
      });
    return () => controller.abort();
  }, [expire, key, load, run]);
  return {
    ...state,
    pending: state.key !== key || state.run !== run || state.pending,
    retry: () => setRun((value) => value + 1),
  };
}

const statuses: Status[] = ['open', 'in_progress', 'resolved'];

export function TicketHistory() {
  const { expire } = useSession();
  const [query, setQuery] = useSearchParams();
  const location = useLocation();
  const q = query.get('q') ?? '';
  const department = query.get('department') ?? '';
  const status = query.get('status') ?? '';
  const current = query.get('page') ?? '1';
  const filters = new URLSearchParams({ limit: '12', page: current });
  if (q) filters.set('q', q);
  if (department) filters.set('department', department);
  if (status) filters.set('status', status);
  const key = filters.toString();
  const load = useCallback((signal: AbortSignal) => portal.tickets(key, signal), [key]);
  const data = useResource<TicketPage>(key, load, expire);
  const from = location.pathname + location.search;
  const options = data.result?.meta.departments ?? [];
  const departments =
    department && !options.includes(department) ? [department, ...options] : options;

  function setParameter(name: string, value: string) {
    const next = new URLSearchParams(query);
    if (name !== 'page') next.delete('page');
    if (value) next.set(name, value);
    else next.delete(name);
    setQuery(next);
  }

  return (
    <>
      <div className="page-heading">
        <div>
          <h1>Riwayat laporan</h1>
          <p>Pantau kendala IT dari seluruh bagian.</p>
        </div>
        {!data.pending && data.result && (
          <div className="result-count" aria-live="polite">
            <strong>{data.result.meta.total}</strong> laporan
          </div>
        )}
      </div>
      <section className="panel" aria-label="Daftar laporan">
        <div className="toolbar">
          <Search key={q} initial={q} onSearch={(value) => setParameter('q', value)} />
          <div className="filter-fields">
            <label>
              <span>Bagian</span>
              <select
                value={department}
                onChange={(e) => setParameter('department', e.target.value)}
              >
                <option value="">Semua bagian</option>
                {departments.map((value) => (
                  <option key={value}>{value}</option>
                ))}
              </select>
            </label>
            <label>
              <span>Status</span>
              <select value={status} onChange={(e) => setParameter('status', e.target.value)}>
                <option value="">Semua status</option>
                {statuses.map((value) => (
                  <option key={value} value={value}>
                    {statusLabel(value)}
                  </option>
                ))}
              </select>
            </label>
          </div>
        </div>
        {data.pending ? (
          <Feedback title="Memuat laporan…" loading />
        ) : data.error ? (
          <Feedback title="Laporan belum dapat dimuat" action="Coba lagi" onAction={data.retry}>
            Periksa koneksi atau pilihan filter Anda.
          </Feedback>
        ) : (
          data.result && (
            <>
              {data.result.data.length ? (
                <TicketTable items={data.result.data} from={from} />
              ) : (
                <Feedback
                  title="Tidak ada laporan"
                  action={q || status || department ? 'Hapus filter' : undefined}
                  onAction={() => setQuery({})}
                >
                  {q || status || department
                    ? 'Coba kata kunci atau filter lain.'
                    : 'Laporan dari formulir web dan WhatsApp akan muncul di sini.'}
                </Feedback>
              )}
              {(data.result.meta.page > 1 || data.result.meta.has_more) && (
                <footer className="pagination" aria-label="Halaman laporan">
                  <span>
                    Halaman {data.result.meta.page} dari{' '}
                    {Math.max(1, Math.ceil(data.result.meta.total / data.result.meta.limit))}
                  </span>
                  <div>
                    <button
                      className="button button--neutral"
                      disabled={data.result.meta.page <= 1}
                      onClick={() =>
                        setParameter('page', String(Math.max(1, data.result!.meta.page - 1)))
                      }
                    >
                      Sebelumnya
                    </button>
                    <button
                      className="button button--neutral"
                      disabled={!data.result.meta.has_more}
                      onClick={() => setParameter('page', String(data.result!.meta.page + 1))}
                    >
                      Berikutnya
                    </button>
                  </div>
                </footer>
              )}
            </>
          )
        )}
      </section>
    </>
  );
}

function Search({ initial, onSearch }: { initial: string; onSearch: (text: string) => void }) {
  const [draft, setDraft] = useState(initial);
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onSearch(draft.trim());
  }
  return (
    <form className="search" onSubmit={submit}>
      <label htmlFor="ticket-search">Cari laporan</label>
      <div>
        <input
          id="ticket-search"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          maxLength={200}
          type="search"
          placeholder="Nomor atau kendala"
        />
        <button className="button button--neutral">Cari</button>
      </div>
    </form>
  );
}

export function TicketTable({
  items,
  from,
  base = '/tickets',
}: {
  items: Ticket[];
  from: string;
  base?: string;
}) {
  return (
    <table className="tickets-table" aria-label="Riwayat laporan">
      <thead>
        <tr>
          <th scope="col">Laporan</th>
          <th scope="col">Bagian</th>
          <th scope="col">Status</th>
          <th scope="col">Dibuat</th>
        </tr>
      </thead>
      <tbody>
        {items.map((item) => (
          <tr key={item.id}>
            <td>
              <Link to={`${base}/${item.id}`} state={{ from }} className="ticket-link">
                <span>{item.reference}</span>
                <strong>{item.problem}</strong>
              </Link>
            </td>
            <td>
              <span className="cell-label">Bagian</span>
              {item.department_name}
            </td>
            <td>
              <span className="cell-label">Status</span>
              <StatusBadge status={item.status} />
            </td>
            <td>
              <span className="cell-label">Dibuat</span>
              <time dateTime={item.created_at}>{dateLabel(item.created_at)}</time>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function TicketDetail() {
  const { expire } = useSession();
  const id = useParams().id ?? '';
  const location = useLocation();
  const navigation = location.state as { from?: string; submitted?: boolean } | null;
  const from = navigation?.from ?? '/tickets';
  const load = useCallback((signal: AbortSignal) => portal.ticket(id, signal), [id]);
  const data = useResource<Ticket>(id, load, expire);
  return (
    <>
      <Link to={from} className="back-link">
        <span aria-hidden="true">←</span> Riwayat laporan
      </Link>
      {data.pending ? (
        <div className="panel">
          <Feedback title="Memuat detail laporan…" loading />
        </div>
      ) : (
        data.error && (
          <div className="panel">
            {data.error instanceof ApiError && data.error.status === 404 ? (
              <Feedback title="Laporan tidak ditemukan">Periksa kembali tautan laporan.</Feedback>
            ) : (
              <Feedback
                title="Detail laporan belum dapat dimuat"
                action="Coba lagi"
                onAction={data.retry}
              >
                Periksa koneksi Anda.
              </Feedback>
            )}
          </div>
        )
      )}
      {!data.pending && data.result && (
        <>
          {navigation?.submitted && (
            <p className="inline-message" role="status">
              Laporan {data.result.reference} berhasil dikirim.
            </p>
          )}
          <Detail ticket={data.result} />
        </>
      )}
    </>
  );
}

export function Detail({ ticket }: { ticket: Ticket }) {
  return (
    <>
      <div className="page-heading detail-heading">
        <div>
          <h1>{ticket.reference}</h1>
          <p>{ticket.department_name}</p>
        </div>
        <StatusBadge status={ticket.status} />
      </div>
      <div className="detail-grid">
        <article className="panel report-content">
          <div>
            <h2>Kendala</h2>
            <p>{ticket.problem}</p>
          </div>
          <div>
            <h2>Lokasi</h2>
            <p>{ticket.location}</p>
          </div>
        </article>
        <aside className="panel report-metadata">
          <h2>Waktu laporan</h2>
          <dl>
            <dt>Sumber</dt>
            <dd>{ticket.source === 'web' ? 'Formulir web' : 'WhatsApp'}</dd>
            <dt>Dibuat</dt>
            <dd>
              <time dateTime={ticket.created_at}>{dateLabel(ticket.created_at)}</time>
            </dd>
            <dt>Diperbarui</dt>
            <dd>
              <time dateTime={ticket.updated_at}>{dateLabel(ticket.updated_at)}</time>
            </dd>
            {ticket.resolved_at && (
              <>
                <dt>Diselesaikan</dt>
                <dd>
                  <time dateTime={ticket.resolved_at}>{dateLabel(ticket.resolved_at)}</time>
                </dd>
              </>
            )}
          </dl>
        </aside>
      </div>
    </>
  );
}
