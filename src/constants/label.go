package constants

// Known WebSocket label categories.
// The same values are used as the first segment of MQTT topics.
const (
	LABEL_DATA     string = "data"
	LABEL_ACK      string = "ack"
	LABEL_COMMAND  string = "command"
	LABEL_ERROR    string = "error"
	LABEL_NOTIFY   string = "notify"
)

// LABEL_CATEGORIES is the set of categories allowed for subscribe and publish.
var LABEL_CATEGORIES = map[string]bool{
	LABEL_DATA:    true,
	LABEL_ACK:     true,
	LABEL_COMMAND: true,
	LABEL_ERROR:   true,
	LABEL_NOTIFY:  true,
}

const (
	// ORIGIN_FIELD marks payloads published by the server itself to the broker.
	// It prevents echoes from being processed twice.
	ORIGIN_FIELD string = "__origin"

	// ORIGIN_WEBSOCKET is the marker value for payloads originating from WebSocket.
	ORIGIN_WEBSOCKET string = "websocket"
)
