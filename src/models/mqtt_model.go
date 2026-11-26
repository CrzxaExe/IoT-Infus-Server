package models

// Model for Infusion Data
type InfusData struct {
	// Tetes Per Menit or Drop Per Minute(DPM)
	// How many drop in a minutes
	TPM float32 `json:"tpm" bson:"tpm"`

	// Infusion liquid type
	InfusType string `json:"infusType" bson:"infusType"`

	// How many liquid left of the infusion
	// Scale 0-100%
	Percent float32 `json:"percent" bson:"percent"`

	// The angle of the servo that clamp the infusion hose
	// It controll how fast the DPM
	// The more higher the value or more squeezing the hose, DPM will drop
	// Range: 0-180
	ServoAngle int16 `json:"servoAngle" bson:"servoAngle"`

	// Total weight of the infusion
	Volume float32 `json:"volume" bson:"volume"`
}

// Model for infusion payload
// From device into MQTT
type InfusPayload struct {
	// Infusion data
	Data InfusData `json:"data" bson:"data"`

	// Device Identifier
	// Device that send the data
	DeviceID string `json:"deviceId" bson:"deviceId"`

	// Patient Identifier
	// Patient the infusion set
	PatientID string `json:"patientId" bson:"patientId"`

	// Room Identifier
	RoomID string `json:"roomId" bson:"roomId"`

	// Time of the payload submited
	// Server will adding this automaticly
	// Format: YYYY-MM-DD SS:MS:NS GMT MST
	Timestamp string `json:"timestamp,omitempty" bson:"timestamp,omitempty"`
}

// Model for accepting command request
type Acknowlegdement struct {
	// Device Identifier
	// Device that send the data
	DeviceID string `json:"deviceId" bson:"deviceId"`

	// Command identifier
	CommandID string `json:"commandId" bson:"commandId"`

	// Time of the acknowledgement submited
	// Server will adding this automaticly
	// Format: YYYY-MM-DD SS:MS:NS GMT MST
	Timestamp string `json:"timestamp,omitempty" bson:"timestamp,omitempty"`
}

type ErrorMessage struct {
	// Device Identifier
	// Device that send the data
	DeviceID string `json:"deviceId" bson:"deviceId"`

	// Error message
	Error string `json:"error" bson:"error"`

	IsFixed bool `json:"isFixed" bson:"isFixed"`

	// Time of the error submited
	// Server will adding this automaticly
	Timestamp string `json:"timestamp,omitempty" bson:"timestamp,omitempty"`
}

// Model for warning notifications sent by a device.
// Notifications are critical and are broadcast to every WebSocket client.
type Notification struct {
	// Device that sent the notification
	DeviceID string `json:"deviceId" bson:"deviceId"`

	// Patient and room identifiers (optional context)
	PatientID string `json:"patientId,omitempty" bson:"patientId,omitempty"`
	RoomID    string `json:"roomId,omitempty" bson:"roomId,omitempty"`

	// Severity of the warning: low | mid | warning | critical
	// Other values are accepted; the constants package lists the known levels.
	Level string `json:"level,omitempty" bson:"level,omitempty"`

	// Notification text
	Message string `json:"message" bson:"message"`

	// Whether the notification has been acknowledged by a user
	IsRead bool `json:"isRead" bson:"isRead"`

	// Whether the issue has been fixed/resolved
	IsResolved bool `json:"isResolved" bson:"isResolved"`

	// Time of the notification
	// Server will adding this automaticly
	Timestamp string `json:"timestamp,omitempty" bson:"timestamp,omitempty"`
}
