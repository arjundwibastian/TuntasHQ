import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router';
import { ApiError, request } from '../api/client';
import { ErrorState, Loading } from '../ui/Feedback';
import { StatusBadge } from '../ui/StatusBadge';
import { formatDate, type Ticket } from './types';
import { useResource } from './useResource';
export function TicketDetail({
  id,
  query,
  revision,
}: {
  id: string;
  query: string;
  revision: number;
}) {
  const [retry, setRetry] = useState(0);
  const load = useCallback(
    (signal: AbortSignal) => request<Ticket>(`/tickets/${encodeURIComponent(id)}`, { signal }),
    [id],
  );
  const result = useResource(`${id}:${revision}:${retry}`, load);
  const title = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (window.matchMedia('(max-width: 1000px)').matches) title.current?.focus();
  }, [id]);
  return (
    <aside className="detail-panel surface" aria-labelledby="detail-title">
      <div className="detail-heading">
        <h2 id="detail-title" ref={title} tabIndex={-1}>
          Detail tiket
        </h2>
        <Link
          className="button quiet"
          to={`/tickets${query}`}
          aria-label="Tutup detail, kembali ke riwayat"
        >
          Tutup <span aria-hidden="true">×</span>
        </Link>
      </div>
      {result.state === 'loading' ? (
        <Loading message="Memuat detail tiket…" />
      ) : result.state === 'error' ? (
        result.error instanceof ApiError &&
        (result.error.status === 404 || result.error.status === 400) ? (
          <div className="feedback" role="status">
            <strong>Tiket tidak ditemukan.</strong>
            <p>Periksa kembali tautan tiket Anda.</p>
            <Link to={`/tickets${query}`}>Kembali ke riwayat</Link>
          </div>
        ) : (
          <ErrorState
            message="Detail tiket belum dapat dimuat."
            onRetry={() => {
              setRetry((value) => value + 1);
            }}
          />
        )
      ) : (
        <>
          <div className="detail-summary">
            <p className="eyebrow">REFERENSI TIKET</p>
            <h3>{result.data.reference}</h3>
            <StatusBadge status={result.data.status} />
          </div>
          <dl className="detail-fields">
            <div>
              <dt>Bagian</dt>
              <dd>{result.data.department_name}</dd>
            </div>
            <div>
              <dt>Kendala</dt>
              <dd className="original-text">{result.data.problem}</dd>
            </div>
            <div>
              <dt>Lokasi</dt>
              <dd className="original-text">{result.data.location}</dd>
            </div>
          </dl>
          <dl className="detail-dates">
            <div>
              <dt>Dibuat</dt>
              <dd>
                <time dateTime={result.data.created_at}>{formatDate(result.data.created_at)}</time>
              </dd>
            </div>
            <div>
              <dt>Diperbarui</dt>
              <dd>
                <time dateTime={result.data.updated_at}>{formatDate(result.data.updated_at)}</time>
              </dd>
            </div>
            {result.data.resolved_at && (
              <div>
                <dt>Diselesaikan</dt>
                <dd>
                  <time dateTime={result.data.resolved_at}>
                    {formatDate(result.data.resolved_at)}
                  </time>
                </dd>
              </div>
            )}
          </dl>
          <p className="detail-footnote">Menampilkan laporan asli dan status terkini.</p>
        </>
      )}
    </aside>
  );
}
