import { useState, type ReactNode } from 'react';
import { NavLink } from 'react-router';
import { useAuth } from '../auth/AuthProvider';
import { Brand } from '../ui/Brand';
export function Shell({ children }: { children: ReactNode }) {
  const { account, logout } = useAuth();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const leave = async () => {
    if (busy) return;
    setBusy(true);
    setError(false);
    try {
      await logout();
    } catch {
      setError(true);
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <a className="skip-link" href="#main-content">
        Langsung ke konten
      </a>
      <header className="app-header">
        <div className="header-inner">
          <NavLink to="/tickets" className="brand-link" aria-label="TuntasHQ, riwayat tiket">
            <Brand />
          </NavLink>
          <nav aria-label="Navigasi utama">
            <NavLink to="/tickets">Riwayat Tiket</NavLink>
          </nav>
          <div className="account">
            <span className="account-avatar" aria-hidden="true">
              {account?.username.slice(0, 1).toUpperCase()}
            </span>
            <span className="account-copy">
              <strong>{account?.username}</strong>
              <span>{account?.department_name}</span>
            </span>
            <button
              className="button quiet"
              onClick={() => {
                void leave();
              }}
              disabled={busy}
            >
              {busy ? 'Keluar…' : 'Keluar'}
            </button>
          </div>
        </div>
      </header>
      {error && (
        <p className="logout-error" role="alert">
          Belum dapat keluar. Periksa koneksi dan coba lagi.
        </p>
      )}
      {children}
      <footer className="app-footer">
        <span>TuntasHQ</span>
        <span>Portal riwayat laporan IT · Waktu Indonesia Barat (WIB)</span>
      </footer>
    </>
  );
}
