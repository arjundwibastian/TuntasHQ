import { type ReportingSession } from './repository.js';

export const guidance =
  'Kirim /report untuk membuat laporan atau /cancel untuk membatalkan. Gunakan perintah tersebut tanpa tambahan teks.';
export const restart = 'Tidak ada sesi laporan aktif. Kirim /report untuk memulai kembali.';
export const expirationNotice =
  'Sesi laporan dibatalkan karena tidak ada aktivitas selama 10 menit atau terjadi kendala sistem. Laporan belum dibuat. Kirim /report untuk memulai kembali.';
export const textRequired =
  'Mohon kirim satu pesan teks atau caption gambar yang tidak kosong, maksimal 2.000 karakter.';

export function currentQuestion(session: ReportingSession): string {
  return session.state === 'waiting_problem'
    ? 'Apa kendala IT yang Anda alami? Mohon jelaskan dalam satu pesan teks.'
    : 'Di mana lokasi kendalanya? Mohon sebutkan gedung dan ruangan dalam satu pesan teks.';
}

export function isActive(session: ReportingSession): boolean {
  return session.state === 'waiting_problem' || session.state === 'waiting_location';
}
