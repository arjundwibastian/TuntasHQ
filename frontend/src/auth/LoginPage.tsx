import { useRef, useState, type FormEvent } from 'react';
import { Navigate, useLocation } from 'react-router';
import { ApiError } from '../api/client';
import { Brand } from '../ui/Brand';
import { useAuth } from './AuthProvider';
export function LoginPage() {
  const { account, login, expired } = useAuth();
  const location = useLocation();
  const from: unknown = (location.state as { from?: unknown } | null)?.from;
  const destination =
    typeof from === 'string' && /^\/tickets(?:\/[^?]*)?(?:\?.*)?$/.test(from) ? from : '/tickets';
  const [showPassword, setShowPassword] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const submitting = useRef(false);
  const errorRef = useRef<HTMLParagraphElement>(null);
  if (account) return <Navigate to={destination} replace />;
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (submitting.current) return;
    const values = new FormData(event.currentTarget);
    const username = values.get('username');
    const password = values.get('password');
    if (typeof username !== 'string' || typeof password !== 'string') return;
    submitting.current = true;
    setBusy(true);
    setError('');
    try {
      await login(username, password);
    } catch (cause: unknown) {
      setError(
        cause instanceof ApiError && cause.status === 401
          ? 'Username atau kata sandi tidak valid.'
          : cause instanceof ApiError && cause.status === 429
            ? 'Terlalu banyak percobaan. Coba lagi dalam satu menit.'
            : 'Tidak dapat menghubungi server. Silakan coba lagi.',
      );
      requestAnimationFrame(() => {
        errorRef.current?.focus();
      });
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };
  return (
    <main className="login-page">
      <div className="login-wrap">
        <Brand />
        <section className="login-card" aria-labelledby="login-title">
          <p className="eyebrow">PORTAL PELAPOR</p>
          <h1 id="login-title">Masuk ke TuntasHQ</h1>
          <p className="muted">Lihat perkembangan laporan IT Anda.</p>
          {expired && (
            <p className="notice" role="status">
              Sesi Anda berakhir. Silakan masuk kembali.
            </p>
          )}
          <form
            onSubmit={(event) => {
              void submit(event);
            }}
            aria-busy={busy}
          >
            <label htmlFor="username">Username</label>
            <input
              id="username"
              name="username"
              autoComplete="username"
              autoCapitalize="none"
              spellCheck={false}
              required
              maxLength={64}
              autoFocus
            />
            <label htmlFor="password">Kata sandi</label>
            <div className="password-input">
              <input
                id="password"
                name="password"
                type={showPassword ? 'text' : 'password'}
                autoComplete="current-password"
                required
                maxLength={1024}
              />
              <button
                type="button"
                aria-label={showPassword ? 'Sembunyikan kata sandi' : 'Tampilkan kata sandi'}
                aria-pressed={showPassword}
                onClick={() => {
                  setShowPassword(!showPassword);
                }}
              >
                {showPassword ? 'Sembunyikan' : 'Lihat'}
              </button>
            </div>
            {error && (
              <p className="form-error" role="alert" tabIndex={-1} ref={errorRef}>
                {error}
              </p>
            )}
            <button className="button primary login-submit" disabled={busy} type="submit">
              {busy ? 'Sedang masuk…' : 'Masuk'}
            </button>
          </form>
          <p className="account-help">Akun disediakan oleh admin.</p>
        </section>
        <p className="login-footnote">Pelaporan melalui WhatsApp. Pemantauan di sini.</p>
      </div>
    </main>
  );
}
