package utils

import (
	"encoding/json"
	"fmt"
	"strings"

	"CrzxaExe/infus-server/src/constants"
)

// ValidateLabel checks WebSocket label syntax.
//
// Labels have the form <category>[/<deviceId>]. Wildcards '+' and '#' are only
// allowed when subscribing (allowWildcard = true).
func ValidateLabel(label string, allowWildcard bool) error {
	if label == "" {
		return fmt.Errorf("label must not be empty")
	}

	parts := strings.Split(label, "/")
	if len(parts) > 2 {
		return fmt.Errorf("label has too many segments: %s", label)
	}
	for _, part := range parts {
		if part == "" {
			return fmt.Errorf("empty label segment: %s", label)
		}
	}

	for i, part := range parts {
		if !allowWildcard && strings.ContainsAny(part, "+#") {
			return fmt.Errorf("wildcards are not allowed when publishing: %s", label)
		}
		if part == "#" {
			if i != len(parts)-1 {
				return fmt.Errorf("'#' is only allowed in the last segment: %s", label)
			}
			continue
		}
		if strings.Contains(part, "#") {
			return fmt.Errorf("'#' must be a full segment: %s", label)
		}
		if part == "+" {
			continue
		}
		if strings.Contains(part, "+") {
			return fmt.Errorf("'+' must be a full segment: %s", label)
		}
	}

	// Label "#" means all categories and is only valid for subscribe.
	if parts[0] == "#" {
		return nil
	}
	if !constants.LABEL_CATEGORIES[parts[0]] {
		return fmt.Errorf("unknown label category: %s", parts[0])
	}

	return nil
}

// MatchLabel matches a concrete label against an MQTT-style subscription pattern.
// '+' matches one segment; '#' matches the remaining segments and must be last.
func MatchLabel(pattern string, label string) bool {
	patternParts := strings.Split(pattern, "/")
	labelParts := strings.Split(label, "/")

	for i, part := range patternParts {
		if part == "#" {
			return i == len(patternParts)-1
		}
		if i >= len(labelParts) {
			return false
		}
		if part == "+" {
			continue
		}
		if part != labelParts[i] {
			return false
		}
	}

	return len(patternParts) == len(labelParts)
}

// LabelToTopic converts a WebSocket label into an MQTT topic.
func LabelToTopic(label string) string {
	return constants.TOPIC + "/" + label
}

// TopicToLabel converts an MQTT topic into a WebSocket label.
func TopicToLabel(topic string) (string, bool) {
	prefix := constants.TOPIC + "/"
	if !strings.HasPrefix(topic, prefix) {
		return "", false
	}

	label := strings.TrimPrefix(topic, prefix)
	if label == "" {
		return "", false
	}
	return label, true
}

// LabelCategory extracts the category segment from a label.
func LabelCategory(label string) string {
	return strings.Split(label, "/")[0]
}

// LabelDevice extracts the deviceId segment from a label, if present.
func LabelDevice(label string) string {
	parts := strings.Split(label, "/")
	if len(parts) > 1 {
		return parts[1]
	}
	return ""
}

// MarkOrigin inserts an origin marker into a JSON payload so broker echoes
// are not processed again by the MQTT handler. The payload must be a JSON object.
func MarkOrigin(payload []byte) ([]byte, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(payload, &object); err != nil {
		return nil, err
	}
	if object == nil {
		return nil, fmt.Errorf("publish payload must be a JSON object")
	}

	value, err := json.Marshal(constants.ORIGIN_WEBSOCKET)
	if err != nil {
		return nil, err
	}
	object[constants.ORIGIN_FIELD] = value

	return json.Marshal(object)
}

// IsOrigin checks whether a payload came from the server's own publish.
func IsOrigin(payload []byte) bool {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(payload, &object); err != nil {
		return false
	}

	var value string
	if err := json.Unmarshal(object[constants.ORIGIN_FIELD], &value); err != nil {
		return false
	}
	return value == constants.ORIGIN_WEBSOCKET
}
