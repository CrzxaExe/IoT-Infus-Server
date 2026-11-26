package constants

// Nilai level notifikasi yang umum dipakai perangkat.
// Nilai lain tetap diterima agar perangkat bisa menambah level baru.
const (
	NOTIFY_LEVEL_LOW     string = "low"
	NOTIFY_LEVEL_MID     string = "mid"
	NOTIFY_LEVEL_WARNING string = "warning"
	NOTIFY_LEVEL_CRITICAL string = "critical"
)

// NOTIFY_LEVELS adalah daftar level notifikasi yang dikenal.
var NOTIFY_LEVELS = map[string]bool{
	NOTIFY_LEVEL_LOW:      true,
	NOTIFY_LEVEL_MID:      true,
	NOTIFY_LEVEL_WARNING:  true,
	NOTIFY_LEVEL_CRITICAL: true,
}
