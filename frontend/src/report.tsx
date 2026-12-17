import { useRef, useState } from 'react';
import type { FormEvent, ReactNode } from 'react';
import { Link, useNavigate } from 'react-router';
import { ApiError, portal, unauthorized } from './api';
import type { TicketFields } from './api';
import { useSession } from './session';

type ReportFormProps = {
  initial?: TicketFields;
  submitLabel: string;
  onSubmit: (fields: TicketFields) => Promise<void>;
  children?: ReactNode;
};

export function ReportForm({ initial, submitLabel, onSubmit, children }: ReportFormProps) {
  const [problem, setProblem] = useState(initial?.problem ?? '');
  const [location, setLocation] = useState(initial?.location ?? '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const submitting = useRef(false);
  const maxLength = 2000;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting.current) return;
    const fields = { problem: problem.trim(), location: location.trim() };
    if (
      [fields.problem, fields.location].some((value) => !value || [...value].length > maxLength)
    ) {
      setError('Isi kendala dan lokasi, masing-masing 1–2.000 karakter.');
      return;
    }
    submitting.current = true;
    setBusy(true);
    setError('');
    try {
      await onSubmit(fields);
    } catch (cause) {
      setError(
        cause instanceof ApiError && cause.status === 404
          ? 'Laporan sudah tidak tersedia.'
          : 'Laporan belum dapat disimpan. Coba lagi.',
      );
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }

  return (
    <form className="report-form" onSubmit={submit}>
      <label htmlFor="report-problem">Kendala</label>
      <textarea
        id="report-problem"
        rows={5}
        value={problem}
        maxLength={maxLength * 2}
        onChange={(event) => setProblem(event.target.value)}
        placeholder="Jelaskan kendala IT yang Anda alami"
        required
        disabled={busy}
      />
      <label htmlFor="report-location">Lokasi</label>
      <textarea
        id="report-location"
        rows={2}
        value={location}
        maxLength={maxLength * 2}
        onChange={(event) => setLocation(event.target.value)}
        placeholder="Gedung A, Lab Komputer 2"
        required
        disabled={busy}
      />
      {error && (
        <p className="inline-message inline-message--error" role="alert">
          {error}
        </p>
      )}
      <div className="form-actions">
        <button className="button button--primary" disabled={busy}>
          {busy ? 'Menyimpan…' : submitLabel}
        </button>
        {children}
      </div>
    </form>
  );
}

export function NewReport() {
  const { state, expire } = useSession();
  const navigate = useNavigate();
  const attempt = useRef<{ payload: string; key: string } | null>(null);

  async function submit(fields: TicketFields) {
    const payload = JSON.stringify(fields);
    if (attempt.current?.payload !== payload) {
      attempt.current = { payload, key: crypto.randomUUID() };
    }
    try {
      const ticket = await portal.submit(fields, attempt.current.key);
      void navigate(`/tickets/${ticket.id}`, { replace: true, state: { submitted: true } });
    } catch (error) {
      if (unauthorized(error)) expire();
      else throw error;
    }
  }

  return (
    <>
      <div className="page-heading">
        <div>
          <h1>Buat laporan</h1>
          {state.kind === 'active' && <p>Bagian {state.account.department_name}</p>}
        </div>
      </div>
      <section className="panel report-entry" aria-label="Formulir laporan">
        <ReportForm submitLabel="Kirim laporan" onSubmit={submit}>
          <Link to="/tickets" className="button button--neutral">
            Batal
          </Link>
        </ReportForm>
        <p className="channel-note">
          Jika nomor Anda terdaftar, Anda juga bisa mengirim <strong>/report</strong> ke bot
          WhatsApp.
        </p>
      </section>
    </>
  );
}
