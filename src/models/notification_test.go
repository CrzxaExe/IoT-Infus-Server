package models

import (
	"encoding/json"
	"testing"

	"CrzxaExe/infus-server/src/constants"
)

func TestNotificationJSONIncludesIsResolved(t *testing.T) {
	notification := Notification{
		DeviceID: "test-001",
		Level:    constants.NOTIFY_LEVEL_WARNING,
		Message:  "Infusion bag is almost empty",
	}

	raw, err := json.Marshal(notification)
	if err != nil {
		t.Fatalf("failed to marshal notification: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("failed to unmarshal notification: %v", err)
	}

	if value, ok := decoded["isResolved"]; !ok || value != false {
		t.Errorf("isResolved = %v (present=%v), want false", value, ok)
	}
	if value := decoded["level"]; value != "warning" {
		t.Errorf("level = %v, want warning", value)
	}
}

func TestKnownNotifyLevels(t *testing.T) {
	for _, level := range []string{
		constants.NOTIFY_LEVEL_LOW,
		constants.NOTIFY_LEVEL_MID,
		constants.NOTIFY_LEVEL_WARNING,
		constants.NOTIFY_LEVEL_CRITICAL,
	} {
		if !constants.NOTIFY_LEVELS[level] {
			t.Errorf("level %q is unknown", level)
		}
	}
	if constants.NOTIFY_LEVELS["info"] {
		t.Error("level 'info' must not be in the new-level list")
	}
}
