export function Loading({ message = 'Memuat tiket…' }: { message?: string }) {
  return (
    <div className="feedback" role="status">
      <span className="loading-dot" aria-hidden="true" />
      {message}
    </div>
  );
}
export function ErrorState({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div className="feedback" role="alert">
      <strong>{message}</strong>
      <p>Periksa koneksi Anda, lalu coba kembali.</p>
      <button className="button secondary" onClick={onRetry}>
        Coba lagi
      </button>
    </div>
  );
}
