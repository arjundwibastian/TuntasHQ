import { useState } from 'react';
import type { FormEvent } from 'react';
import { Link, Navigate, useLocation } from 'react-router';
import { ApiError } from './api';
import { useSession } from './session';
import { Brand, Feedback } from './ui';

export function Login() {
  const { state, login, restore } = useSession();
  const location = useLocation();
  const intended = (location.state as { from?: string } | null)?.from;
  if (state.kind === 'active')
    return (
      <Navigate to={intended?.match(/^\/tickets(?:[/?]|$)/) ? intended : '/tickets'} replace />
    );

  return (
    <main className="login-layout">
      <aside className="login-cover">
        <Brand />
        <div className="cover-copy">
          <p className="overline">Portal pelapor</p>
          <p className="cover-title">Laporan Kendala IT</p>
          <p>Buat dan pantau laporan dari seluruh bagian.</p>
        </div>
        <p className="cover-note">
          Kirim laporan lewat formulir web atau gunakan <strong>/report</strong> di bot WhatsApp
          jika nomor Anda terdaftar.
        </p>
      </aside>
      <section className="login-side">
        <div className="login-card">
          {state.kind === 'loading' ? (
            <Feedback title="Memeriksa sesi." loading />
          ) : state.kind === 'unavailable' ? (
            <Feedback title="Sesi belum dapat diperiksa" action="Coba lagi" onAction={restore}>
              Periksa koneksi Anda.
            </Feedback>
          ) : (
            <>
              <h1>Masuk</h1>
              <p className="muted">Gunakan akun yang diberikan oleh admin.</p>
              {state.kind === 'anonymous' && state.expired && (
                <p className="inline-message" role="status">
                  Sesi Anda telah berakhir. Silakan masuk kembali.
                </p>
              )}
              <LoginForm login={login} />
              <Link to="/admin" className="login-switch">
                Masuk sebagai admin
              </Link>
            </>
          )}
        </div>
      </section>
    </main>
  );
}

export function LoginForm({
  login,
  maxUsernameLength = 64,
}: {
  login: (username: string, password: string) => Promise<void>;
  maxUsernameLength?: number;
}) {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [show, setShow] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setError('');
    setBusy(true);
    try {
      await login(username, password);
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 401)
        setError('Nama pengguna atau kata sandi salah, atau akun tidak aktif.');
      else if (cause instanceof ApiError && cause.status === 429)
        setError('Terlalu banyak percobaan. Coba lagi dalam satu menit.');
      else setError('Tidak dapat terhubung. Coba masuk kembali.');
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="login-form" onSubmit={submit}>
      <label htmlFor="username">Nama pengguna</label>
      <input
        id="username"
        autoComplete="username"
        autoCapitalize="none"
        value={username}
        onChange={(event) => setUsername(event.target.value)}
        maxLength={maxUsernameLength}
        required
        disabled={busy}
      />
      <label htmlFor="password">Kata sandi</label>
      <div className="password-field">
        <input
          id="password"
          type={show ? 'text' : 'password'}
          autoComplete="current-password"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          required
          disabled={busy}
          maxLength={1024}
        />
        <button
          type="button"
          className="text-button"
          aria-controls="password"
          aria-pressed={show}
          onClick={() => setShow(!show)}
        >
          {show ? 'Sembunyikan' : 'Tampilkan'}
        </button>
      </div>
      {error && (
        <p className="inline-message inline-message--error" role="alert">
          {error}
        </p>
      )}
      <button className="button button--primary" disabled={busy}>
        {busy ? 'Memeriksa…' : 'Masuk'}
      </button>
    </form>
  );
}
