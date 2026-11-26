package models

import (
	"encoding/json"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Aksi yang dikirim klien WebSocket ke server.
const (
	ActionSubscribe   string = "subscribe"
	ActionUnsubscribe string = "unsubscribe"
	ActionPublish     string = "publish"
)

// Jenis pesan yang dikirim server ke klien WebSocket.
const (
	EventSubscribed      string = "subscribed"
	EventUnsubscribed    string = "unsubscribed"
	EventPublished       string = "published"
	EventError           string = "error"
	EventData            string = "data"
	EventAcknowledgement string = "acknowledgement"
	EventCommand         string = "command"
	EventDeviceError     string = "deviceError"
	EventNotification         string = "notification"
	EventNotificationSnapshot string = "notificationSnapshot"
)

// Models for commanding IoT.
// From Websocket into MQTT
type Command[T any] struct {
	// Command identifier
	ID bson.ObjectID `json:"_id" bson:"_id"`

	// Type of commands
	// Value: set | reset
	Type string `json:"type" bson:"type"`

	// Device identifier
	// ID of the device want to give the command
	DeviceID string `json:"deviceId" bson:"deviceId"`

	// Time of the command submited
	// Server will adding this automaticly
	// Format: YYYY-MM-DD SS:MS:NS GMT MST
	Timestamp string `json:"timestamp,omitempty" bson:"timestamp"`

	// Device validation
	// Device has accept the command and the time it accepted
	IsSuccess        bool   `json:"isSuccess" bson:"isSuccess"`
	SuccessTimestamp string `json:"successTimestamp" bson:"successTimestamp"`

	// Data of the command
	// To controll the device
	Data T `json:"data" bson:"data"`
}

// WSRequest adalah pesan kontrol yang dikirim klien WebSocket.
type WSRequest struct {
	Action    string          `json:"action"`
	RequestID string          `json:"requestId,omitempty"`
	Labels    []string        `json:"labels,omitempty"`
	Label     string          `json:"label,omitempty"`
	Replay    *bool           `json:"replay,omitempty"`
	Data      json.RawMessage `json:"data,omitempty"`
}

// WSSnapshot memetakan label ke kumpulan dokumen terakhir dari database.
type WSSnapshot map[string]any

// WSAck adalah balasan kontrol dari server ke klien WebSocket.
type WSAck struct {
	Type      string     `json:"type"`
	RequestID string     `json:"requestId,omitempty"`
	Labels    []string   `json:"labels,omitempty"`
	Label     string     `json:"label,omitempty"`
	Message   string     `json:"message,omitempty"`
	Data      WSSnapshot `json:"data,omitempty"`
}

// Models used to wrapping data into Websocket clients
type WebsocketPayload[T any] struct {
	// Type of request
	Type string `json:"type" bson:"type"`

	// Message of request
	// (Optional)
	Message string `json:"message" bson:"message"`

	// The data
	Data T `json:"data" bson:"data"`
}
