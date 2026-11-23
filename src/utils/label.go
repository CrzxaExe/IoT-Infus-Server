package utils

import (
	"encoding/json"
	"fmt"
	"strings"

	"CrzxaExe/infus-server/src/constants"
)

// ValidateLabel memeriksa sintaks label WebSocket.
//
// Label berbentuk <kategori>[/<deviceId>]. Wildcard '+' dan '#' hanya boleh
// dipakai saat subscribe (allowWildcard = true).
func ValidateLabel(label string, allowWildcard bool) error {
	if label == "" {
		return fmt.Errorf("label tidak boleh kosong")
	}

	parts := strings.Split(label, "/")
	if len(parts) > 2 {
		return fmt.Errorf("label memiliki terlalu banyak segmen: %s", label)
	}
	for _, part := range parts {
		if part == "" {
			return fmt.Errorf("segmen label kosong: %s", label)
		}
	}

	for i, part := range parts {
		if !allowWildcard && strings.ContainsAny(part, "+#") {
			return fmt.Errorf("wildcard tidak diperbolehkan untuk publish: %s", label)
		}
		if part == "#" {
			if i != len(parts)-1 {
				return fmt.Errorf("'#' hanya boleh di segmen terakhir: %s", label)
			}
			continue
		}
		if strings.Contains(part, "#") {
			return fmt.Errorf("'#' harus menjadi segmen penuh: %s", label)
		}
		if part == "+" {
			continue
		}
		if strings.Contains(part, "+") {
			return fmt.Errorf("'+' harus menjadi segmen penuh: %s", label)
		}
	}

	// Label "#" berarti semua kategori dan hanya valid untuk subscribe.
	if parts[0] == "#" {
		return nil
	}
	if !constants.LABEL_CATEGORIES[parts[0]] {
		return fmt.Errorf("kategori label tidak dikenal: %s", parts[0])
	}

	return nil
}

// MatchLabel mencocokkan label konkret dengan pola subscribe ala MQTT.
// '+' cocok dengan satu segmen, '#' cocok dengan sisa segmen dan harus terakhir.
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

// LabelToTopic mengubah label WebSocket menjadi topic MQTT.
func LabelToTopic(label string) string {
	return constants.TOPIC + "/" + label
}

// TopicToLabel mengubah topic MQTT menjadi label WebSocket.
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

// LabelCategory mengambil segmen kategori dari sebuah label.
func LabelCategory(label string) string {
	return strings.Split(label, "/")[0]
}

// LabelDevice mengambil segmen deviceId dari sebuah label, bila ada.
func LabelDevice(label string) string {
	parts := strings.Split(label, "/")
	if len(parts) > 1 {
		return parts[1]
	}
	return ""
}

// MarkOrigin menyisipkan penanda asal ke payload JSON agar echo dari broker
// tidak diproses ulang oleh handler MQTT. Payload harus berupa objek JSON.
func MarkOrigin(payload []byte) ([]byte, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(payload, &object); err != nil {
		return nil, err
	}
	if object == nil {
		return nil, fmt.Errorf("payload publish harus berupa objek JSON")
	}

	value, err := json.Marshal(constants.ORIGIN_WEBSOCKET)
	if err != nil {
		return nil, err
	}
	object[constants.ORIGIN_FIELD] = value

	return json.Marshal(object)
}

// IsOrigin mengecek apakah payload berasal dari publish server sendiri.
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
