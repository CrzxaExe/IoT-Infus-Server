package models

import "go.mongodb.org/mongo-driver/v2/bson"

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

// Model for sending all data for first connecting to ws
type WebsocketJoinData struct {

	// All data of commands
	Commands []Command[any] `json:"commands" bson:"commands"`

	// All device data
	Data []InfusPayload `json:"data" bson:"data"`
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
