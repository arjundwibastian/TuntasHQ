import { useCallback, useEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import {
  Link,
  Outlet,
  useLocation,
  useNavigate,
  useOutletContext,
  useParams,
  useSearchParams,
} from 'react-router';
import { admin, ApiError, unauthorized } from './api';
import type { AdminTicketDetail, TicketAction, TicketFields } from './api';
import { LoginForm } from './login';
import { ReportForm } from './report';
import { Detail, TicketTable, useResource } from './tickets';
import { Brand, dateLabel, Feedback } from './ui';

type AdminContext = { token: string; expire: () => void };

export function AdminShell() {
  const [session, setSession] = useState<Awaited<ReturnType<typeof admin.login>>>();
  const [expired, setExpired] = useState(false);
  const [logoutError, setLogoutError] = useState(false);
  const [signingOut, setSigningOut] = useState(false);
  const expire = useCallback(() => {
    setSession(undefined);
    setExpired(true);
  }, []);

  useEffect(() => {
    if (!session) return;
    const timer = window.setTimeout(
      expire,
      Math.max(0, Date.parse(session.expires_at) - Date.now()),
    );
    return () => window.clearTimeout(timer);
  }, [expire, session]);

  if (!session) {
    return (
      <main className="login-side standalone">
        <section className="login-card">
          <h1>Masuk admin</h1>
          <p className="muted">Gunakan akun admin untuk mengelola laporan.</p>
          {expired && (
            <p className="inline-message" role="status">
              Sesi admin telah berakhir.
            </p>
          )}
          <LoginForm
            maxUsernameLength={100}
            login={async (username, password) => {
              setSession(await admin.login(username, password));
              setExpired(false);
            }}
          />
          <Link to="/tickets" className="login-switch">
            Portal pelapor
          </Link>
        </section>
      </main>
    );
  }
  const token = session.token;

  async function signOut() {
    setSigningOut(true);
    setLogoutError(false);
    try {
      await admin.logout(token);
      setSession(undefined);
    } catch (cause) {
      if (unauthorized(cause)) setSession(undefined);
      else setLogoutError(true);
    } finally {
      setSigningOut(false);
    }
  }

  return (
    <div className="workspace">
      <a className="skip-link" href="#content">
        Lewati ke konten
      </a>
      <aside className="sidebar">
        <Link to="/admin" className="brand-link" aria-label="TuntasHQ, kelola laporan">
          <Brand />
        </Link>
        <nav aria-label="Navigasi admin">
          <Link to="/admin" className="nav-current">
            Kelola laporan
          </Link>
        </nav>
      </aside>
      <div className="work-area">
        <header className="topbar">
          <span className="section-name">Portal Admin</span>
          <button
            className="button button--neutral logout"
            disabled={signingOut}
            onClick={() => void signOut()}
          >
            Keluar
          </button>
        </header>
        <main className="content" id="content">
          {logoutError && (
            <p className="inline-message inline-message--error" role="alert">
              Belum berhasil keluar. Coba lagi.
            </p>
          )}
          <Outlet context={{ token, expire } satisfies AdminContext} />
        </main>
      </div>
    </div>
  );
}

export function AdminTickets() {
  const { token, expire } = useOutletContext<AdminContext>();
  const [query, setQuery] = useSearchParams();
  const location = useLocation();
  const page = query.get('page') ?? '1';
  const load = useCallback(
    (signal: AbortSignal) => admin.tickets(token, page, signal),
    [token, page],
  );
  const { pending, error, result, retry } = useResource(page, load, expire);

  return (
    <>
      <div className="page-heading">
        <h1>Kelola laporan</h1>
      </div>
      <section className="panel" aria-label="Daftar laporan">
        {pending ? (
          <Feedback title="Memuat laporan." loading />
        ) : error ? (
          <Feedback title="Laporan belum dapat dimuat" action="Coba lagi" onAction={retry} />
        ) : (
          result && (
            <>
              {result.data.length ? (
                <TicketTable
                  items={result.data}
                  from={location.pathname + location.search}
                  base="/admin/tickets"
                />
              ) : (
                <Feedback title="Tidak ada laporan di halaman ini" />
              )}
              {(result.meta.page > 1 || result.meta.has_more) && (
                <footer className="pagination" aria-label="Halaman laporan">
                  <span>Halaman {result.meta.page}</span>
                  <div>
                    <button
                      className="button button--neutral"
                      disabled={result.meta.page <= 1}
                      onClick={() => setQuery({ page: String(result.meta.page - 1) })}
                    >
                      Sebelumnya
                    </button>
                    <button
                      className="button button--neutral"
                      disabled={!result.meta.has_more}
                      onClick={() => setQuery({ page: String(result.meta.page + 1) })}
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

export function AdminDetail() {
  const { token, expire } = useOutletContext<AdminContext>();
  const { id = '' } = useParams();
  const location = useLocation();
  const from = (location.state as { from?: string } | null)?.from ?? '/admin';
  const load = useCallback((signal: AbortSignal) => admin.ticket(token, id, signal), [token, id]);
  const { pending, error, result, retry } = useResource(id, load, expire);

  return (
    <>
      <Link to={from} className="back-link">
        ‹ Daftar laporan
      </Link>
      {pending ? (
        <div className="panel">
          <Feedback title="Memuat laporan." loading />
        </div>
      ) : error ? (
        <div className="panel">
          {error instanceof ApiError && error.status === 404 ? (
            <Feedback title="Laporan tidak ditemukan" />
          ) : (
            <Feedback title="Laporan belum dapat dimuat" action="Coba lagi" onAction={retry} />
          )}
        </div>
      ) : (
        result && (
          <>
            <Detail ticket={result} />
            <Management key={result.id} ticket={result} reload={retry} />
          </>
        )
      )}
    </>
  );
}

function Management({ ticket, reload }: { ticket: AdminTicketDetail; reload: () => void }) {
  const { token, expire } = useOutletContext<AdminContext>();
  const navigate = useNavigate();
  const submitting = useRef(false);
  const [edit, setEdit] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [busy, setBusy] = useState(false);
  const [details, setDetails] = useState('');
  const [error, setError] = useState('');

  async function mutate(action: () => Promise<unknown>, onSuccess = reload) {
    if (submitting.current) return;
    submitting.current = true;
    setBusy(true);
    setError('');
    try {
      await action();
      onSuccess();
    } catch (cause) {
      if (unauthorized(cause)) expire();
      else if (cause instanceof ApiError && (cause.status === 404 || cause.status === 409))
        setError('Laporan sudah berubah. Muat ulang untuk melihat kondisi terbaru.');
      else setError('Perubahan belum dapat disimpan. Coba lagi.');
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }

  function addAction(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const button = (event.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null;
    const value = details.trim();
    if (!value || [...value].length > 4000) {
      setError('Isi catatan tindakan dengan 1–4.000 karakter.');
      return;
    }
    void mutate(() => admin.addAction(token, ticket.id, value, button?.value === 'resolve'));
  }

  return (
    <section className="panel admin-management" aria-label="Pengelolaan laporan">
      <h2>Pengelolaan laporan</h2>
      {edit ? (
        <ReportForm
          initial={ticket}
          submitLabel="Simpan perubahan"
          onSubmit={async (fields) => {
            const changes: Partial<TicketFields> = {};
            if (fields.problem !== ticket.problem) changes.problem = fields.problem;
            if (fields.location !== ticket.location) changes.location = fields.location;
            if (Object.keys(changes).length === 0) {
              setEdit(false);
              return;
            }
            try {
              await admin.update(token, ticket.id, changes);
              reload();
            } catch (cause) {
              if (unauthorized(cause)) expire();
              else throw cause;
            }
          }}
        >
          <button type="button" className="button button--neutral" onClick={() => setEdit(false)}>
            Batal
          </button>
        </ReportForm>
      ) : (
        <div className="form-actions">
          <button
            className="button button--neutral"
            disabled={busy || deleting}
            onClick={() => setEdit(true)}
          >
            Edit laporan
          </button>
          <button
            className="button button--danger"
            disabled={busy || deleting}
            onClick={() => setDeleting(true)}
          >
            Hapus laporan
          </button>
        </div>
      )}
      {deleting && (
        <div className="inline-message inline-message--error">
          <p>Hapus laporan {ticket.reference} dari riwayat?</p>
          <div className="form-actions">
            <button
              className="button button--danger"
              disabled={busy}
              onClick={() =>
                void mutate(
                  () => admin.remove(token, ticket.id),
                  () => void navigate('/admin', { replace: true }),
                )
              }
            >
              Ya, hapus laporan
            </button>
            <button
              className="button button--neutral"
              disabled={busy}
              onClick={() => setDeleting(false)}
            >
              Batal
            </button>
          </div>
        </div>
      )}
      <h2>Tindakan</h2>
      {ticket.actions.map((action) => (
        <ActionNote
          key={action.id}
          action={action}
          disabled={busy || edit || deleting}
          save={(value) => void mutate(() => admin.action(token, ticket.id, action.id, value))}
          remove={() => void mutate(() => admin.action(token, ticket.id, action.id))}
        />
      ))}
      {ticket.status !== 'resolved' && (
        <form className="report-form" onSubmit={addAction}>
          <label htmlFor="action-details">Catatan tindakan</label>
          <textarea
            id="action-details"
            rows={3}
            value={details}
            required
            maxLength={8000}
            onChange={(event) => setDetails(event.target.value)}
            disabled={busy || edit || deleting}
          />
          <div className="form-actions">
            <button className="button button--neutral" disabled={busy || edit || deleting}>
              Catat tindakan
            </button>
            <button
              className="button button--primary"
              value="resolve"
              disabled={busy || edit || deleting}
            >
              Selesaikan laporan
            </button>
          </div>
        </form>
      )}
      {error && (
        <p className="inline-message inline-message--error" role="alert">
          {error}
        </p>
      )}
    </section>
  );
}

function ActionNote({
  action,
  disabled,
  save,
  remove,
}: {
  action: TicketAction;
  disabled: boolean;
  save: (value: string) => void;
  remove: () => void;
}) {
  const [editing, setEditing] = useState(false);
  const [details, setDetails] = useState(action.details);
  const valid = details.trim().length > 0 && [...details.trim()].length <= 4000;
  return (
    <article className="action-note">
      <p className="muted">
        {action.kind === 'final' ? 'Penyelesaian' : 'Tindakan'} · {dateLabel(action.created_at)}
      </p>
      {editing ? (
        <form
          className="report-form"
          onSubmit={(event) => {
            event.preventDefault();
            if (valid) save(details.trim());
          }}
        >
          <label htmlFor={`action-${action.id}`}>Ubah catatan</label>
          <textarea
            id={`action-${action.id}`}
            rows={3}
            value={details}
            required
            maxLength={8000}
            onChange={(event) => setDetails(event.target.value)}
            disabled={disabled}
          />
          <div className="form-actions">
            <button className="button button--primary" disabled={disabled || !valid}>
              Simpan catatan
            </button>
            <button
              type="button"
              className="button button--neutral"
              onClick={() => setEditing(false)}
            >
              Batal
            </button>
          </div>
        </form>
      ) : (
        <>
          <p>{action.details}</p>
          <div className="form-actions">
            <button
              className="button button--neutral"
              disabled={disabled}
              onClick={() => {
                setDetails(action.details);
                setEditing(true);
              }}
            >
              Edit catatan
            </button>
            {action.kind === 'ordinary' && (
              <button
                className="button button--neutral"
                disabled={disabled}
                onClick={() => {
                  if (window.confirm('Hapus catatan tindakan ini?')) remove();
                }}
              >
                Hapus catatan
              </button>
            )}
          </div>
        </>
      )}
    </article>
  );
}
