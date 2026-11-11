import { useCallback, useState } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router';
import { request } from '../api/client';
import { Shell } from '../app/Shell';
import { ErrorState, Loading } from '../ui/Feedback';
import { TicketDetail } from './TicketDetail';
import { TicketFilters } from './TicketFilters';
import { TicketList } from './TicketList';
import { statusLabels, type TicketPage } from './types';
import { useResource } from './useResource';
const limit = 12;
export function TicketHistory() {
  const { ticketId } = useParams();
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const [revision, setRevision] = useState(0);
  const q = (params.get('q') ?? '').slice(0, 200);
  const statusParam = params.get('status') ?? '';
  const status = Object.hasOwn(statusLabels, statusParam) ? statusParam : '';
  const department = (params.get('department') ?? '').slice(0, 200);
  const pageParam = Number(params.get('page') ?? '1');
  const page =
    Number.isInteger(pageParam) && pageParam >= 1 && pageParam <= 1_000_000 ? pageParam : 1;
  const query = new URLSearchParams({ page: String(page), limit: String(limit) });
  if (q) query.set('q', q);
  if (status) query.set('status', status);
  if (department) query.set('department', department);
  const apiQuery = query.toString();
  const load = useCallback(
    (signal: AbortSignal) => request<TicketPage>(`/tickets?${apiQuery}`, { signal }),
    [apiQuery],
  );
  const result = useResource(`${apiQuery}:${revision}`, load);
  const urlQuery = params.size ? `?${params.toString()}` : '';
  const change = (name: 'q' | 'status' | 'department', value: string) => {
    const next = new URLSearchParams(params);
    if (value) next.set(name, value);
    else next.delete(name);
    next.delete('page');
    void navigate(`/tickets${next.size ? `?${next.toString()}` : ''}`);
  };
  const toPage = (value: number) => {
    const next = new URLSearchParams(params);
    next.set('page', String(value));
    void navigate(`/tickets?${next.toString()}`);
  };
  const filtered = Boolean(q || status || department);
  return (
    <Shell>
      <main id="main-content" className={`history-page${ticketId ? ' has-detail' : ''}`}>
        <div className="page-heading">
          <div>
            <p className="eyebrow">PORTAL PELAPOR</p>
            <h1>Riwayat Tiket</h1>
            <p className="muted">Pantau laporan IT dari seluruh bagian.</p>
          </div>
          <button
            className="button secondary refresh-button"
            onClick={() => {
              setRevision((value) => value + 1);
            }}
            disabled={result.state === 'loading'}
          >
            <span aria-hidden="true">↻</span> Muat ulang
          </button>
        </div>
        <div className="guidance">
          <span className="guidance-icon" aria-hidden="true">
            i
          </span>
          <p>
            Buat laporan baru melalui WhatsApp dengan <code>/report</code>.
          </p>
        </div>
        <div className={`history-layout${ticketId ? ' split-layout' : ''}`}>
          <section className="history-list surface" aria-label="Daftar tiket">
            <TicketFilters
              q={q}
              status={status}
              department={department}
              departments={result.state === 'ready' ? result.data.departments : []}
              change={change}
            />
            <div className="results-heading">
              <h2>Semua tiket</h2>
              <p aria-live="polite">
                {result.state === 'ready'
                  ? `${result.data.total} tiket${filtered ? ' ditemukan' : ' tercatat'}`
                  : result.state === 'loading'
                    ? 'Memuat…'
                    : 'Gagal memuat'}
              </p>
            </div>
            {result.state === 'loading' ? (
              <Loading />
            ) : result.state === 'error' ? (
              <ErrorState
                message="Riwayat tiket belum dapat dimuat."
                onRetry={() => {
                  setRevision((value) => value + 1);
                }}
              />
            ) : result.data.data.length === 0 ? (
              <div className="feedback" role="status">
                <span className="empty-mark" aria-hidden="true">
                  —
                </span>
                <h3>
                  {filtered
                    ? 'Tidak ada tiket yang sesuai.'
                    : page > 1
                      ? 'Halaman ini tidak berisi tiket.'
                      : 'Belum ada riwayat tiket.'}
                </h3>
                <p>
                  {filtered
                    ? 'Coba kata kunci atau filter yang berbeda.'
                    : page > 1
                      ? 'Kembali ke halaman pertama untuk melihat riwayat.'
                      : 'Laporan yang dikirim melalui WhatsApp akan muncul di sini.'}
                </p>
                {(filtered || page > 1) && (
                  <button
                    className="button secondary"
                    onClick={() => {
                      void navigate('/tickets');
                    }}
                  >
                    Tampilkan semua tiket
                  </button>
                )}
              </div>
            ) : (
              <TicketList tickets={result.data.data} selected={ticketId} query={urlQuery} />
            )}
            {result.state === 'ready' && result.data.total > 0 && (
              <nav className="pagination" aria-label="Halaman tiket">
                <span>
                  Halaman {page} dari {Math.max(1, Math.ceil(result.data.total / limit))}
                </span>
                <div>
                  <button
                    className="button secondary"
                    disabled={page <= 1}
                    onClick={() => {
                      toPage(page - 1);
                    }}
                  >
                    Sebelumnya
                  </button>
                  <button
                    className="button secondary"
                    disabled={page * limit >= result.data.total}
                    onClick={() => {
                      toPage(page + 1);
                    }}
                  >
                    Berikutnya
                  </button>
                </div>
              </nav>
            )}
          </section>
          {ticketId && (
            <TicketDetail key={ticketId} id={ticketId} query={urlQuery} revision={revision} />
          )}
        </div>
      </main>
    </Shell>
  );
}
