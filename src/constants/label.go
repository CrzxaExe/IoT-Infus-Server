package constants

// Kategori label yang dikenal di sisi WebSocket.
// Kategori yang sama dipakai sebagai segmen pertama topic MQTT.
const (
	LABEL_DATA     string = "data"
	LABEL_ACK      string = "ack"
	LABEL_COMMAND  string = "command"
	LABEL_ERROR    string = "error"
	LABEL_NOTIFY   string = "notify"
)

// LABEL_CATEGORIES adalah daftar kategori yang diizinkan untuk subscribe maupun publish.
var LABEL_CATEGORIES = map[string]bool{
	LABEL_DATA:    true,
	LABEL_ACK:     true,
	LABEL_COMMAND: true,
	LABEL_ERROR:   true,
	LABEL_NOTIFY:  true,
}

const (
	// ORIGIN_FIELD menandai payload yang dipublish server sendiri ke broker.
	// Dipakai agar echo tidak diproses dua kali.
	ORIGIN_FIELD string = "__origin"

	// ORIGIN_WEBSOCKET adalah nilai penanda untuk payload yang berasal dari WebSocket.
	ORIGIN_WEBSOCKET string = "websocket"
)
