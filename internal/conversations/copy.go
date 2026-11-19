package conversations

const Guidance = "Kirim /report untuk membuat laporan atau /cancel untuk membatalkan. Gunakan perintah tersebut tanpa tambahan teks."
const Restart = "Tidak ada sesi laporan aktif. Kirim /report untuk memulai kembali."
const ExpirationNotice = "Sesi laporan dibatalkan karena tidak ada aktivitas selama 10 menit atau terjadi kendala sistem. Laporan belum dibuat. Kirim /report untuk memulai kembali."
const TextRequired = "Mohon kirim satu pesan teks atau caption gambar yang tidak kosong, maksimal 2.000 karakter."

func question(s *Session) string {
	if s.State == "waiting_problem" {
		return "Apa kendala IT yang Anda alami? Mohon jelaskan dalam satu pesan teks."
	}
	return "Di mana lokasi kendalanya? Mohon sebutkan gedung dan ruangan dalam satu pesan teks."
}
