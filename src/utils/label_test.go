package utils

import (
	"testing"

	"CrzxaExe/infus-server/src/constants"
)

func TestMatchLabel(t *testing.T) {
	tests := []struct {
		pattern string
		label   string
		want    bool
	}{
		{"data", "data", true},
		{"data", "data/test-001", false},
		{"data/test-001", "data/test-001", true},
		{"data/+", "data/test-001", true},
		{"data/+", "data/test-001/extra", false},
		{"data/#", "data", true},
		{"data/#", "data/test-001", true},
		{"data/#", "data/test-001/extra", true},
		{"#", "command", true},
		{"#", "error/test-001", true},
		{"ack/+", "data/test-001", false},
		{"+/#", "data/test-001", true},
	}

	for _, test := range tests {
		if got := MatchLabel(test.pattern, test.label); got != test.want {
			t.Errorf("MatchLabel(%q, %q) = %v, ingin %v", test.pattern, test.label, got, test.want)
		}
	}
}

func TestValidateLabel(t *testing.T) {
	validSubscribe := []string{"data", "data/test-001", "data/+", "data/#", "ack/#", "#", "command", "error/test-001", "notify/test-001"}
	for _, label := range validSubscribe {
		if err := ValidateLabel(label, true); err != nil {
			t.Errorf("ValidateLabel(%q, true) gagal: %v", label, err)
		}
	}

	invalid := []string{"", "data/", "/data", "sensor/test-001", "data/a/b/c", "data/#/extra", "data/a#", "data/a+b"}
	for _, label := range invalid {
		if err := ValidateLabel(label, true); err == nil {
			t.Errorf("ValidateLabel(%q, true) seharusnya gagal", label)
		}
	}

	if err := ValidateLabel("data/test-001", false); err != nil {
		t.Errorf("label konkret ditolak saat publish: %v", err)
	}
	for _, label := range []string{"data/+", "data/#", "#"} {
		if err := ValidateLabel(label, false); err == nil {
			t.Errorf("ValidateLabel(%q, false) seharusnya gagal", label)
		}
	}
}

func TestLabelTopicConversion(t *testing.T) {
	const label = "data/test-001"
	topic := LabelToTopic(label)
	if topic != "medical/infusion/data/test-001" {
		t.Fatalf("LabelToTopic = %q", topic)
	}

	got, ok := TopicToLabel(topic)
	if !ok || got != label {
		t.Fatalf("TopicToLabel = %q, %v", got, ok)
	}
	if _, ok := TopicToLabel("other/data/test-001"); ok {
		t.Fatal("topic dengan prefix berbeda seharusnya ditolak")
	}

	if got := LabelCategory(label); got != constants.LABEL_DATA {
		t.Errorf("LabelCategory = %q", got)
	}
	if got := LabelDevice(label); got != "test-001" {
		t.Errorf("LabelDevice = %q", got)
	}
	if got := LabelDevice("data"); got != "" {
		t.Errorf("LabelDevice tanpa device = %q", got)
	}
}

func TestOriginMarker(t *testing.T) {
	payload := []byte(`{"deviceId":"test-001","data":{"tpm":30}}`)
	if IsOrigin(payload) {
		t.Fatal("payload biasa tidak boleh terdeteksi sebagai echo")
	}

	marked, err := MarkOrigin(payload)
	if err != nil {
		t.Fatalf("MarkOrigin gagal: %v", err)
	}
	if !IsOrigin(marked) {
		t.Fatalf("penanda tidak terdeteksi: %s", marked)
	}
	if string(payload) != `{"deviceId":"test-001","data":{"tpm":30}}` {
		t.Fatal("MarkOrigin mengubah payload asli")
	}

	if _, err := MarkOrigin([]byte(`[1,2,3]`)); err == nil {
		t.Fatal("payload array seharusnya ditolak")
	}
	if IsOrigin([]byte(`bukan json`)) {
		t.Fatal("payload bukan json seharusnya bukan echo")
	}
}
