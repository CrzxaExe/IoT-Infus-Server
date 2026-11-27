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
			t.Errorf("MatchLabel(%q, %q) = %v, want %v", test.pattern, test.label, got, test.want)
		}
	}
}

func TestValidateLabel(t *testing.T) {
	validSubscribe := []string{"data", "data/test-001", "data/+", "data/#", "ack/#", "#", "command", "error/test-001", "notify/test-001"}
	for _, label := range validSubscribe {
		if err := ValidateLabel(label, true); err != nil {
			t.Errorf("ValidateLabel(%q, true) failed: %v", label, err)
		}
	}

	invalid := []string{"", "data/", "/data", "sensor/test-001", "data/a/b/c", "data/#/extra", "data/a#", "data/a+b"}
	for _, label := range invalid {
		if err := ValidateLabel(label, true); err == nil {
			t.Errorf("ValidateLabel(%q, true) should fail", label)
		}
	}

	if err := ValidateLabel("data/test-001", false); err != nil {
		t.Errorf("concrete label rejected on publish: %v", err)
	}
	for _, label := range []string{"data/+", "data/#", "#"} {
		if err := ValidateLabel(label, false); err == nil {
			t.Errorf("ValidateLabel(%q, false) should fail", label)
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
		t.Fatal("topic with a different prefix should be rejected")
	}

	if got := LabelCategory(label); got != constants.LABEL_DATA {
		t.Errorf("LabelCategory = %q", got)
	}
	if got := LabelDevice(label); got != "test-001" {
		t.Errorf("LabelDevice = %q", got)
	}
	if got := LabelDevice("data"); got != "" {
		t.Errorf("LabelDevice without device = %q", got)
	}
}

func TestOriginMarker(t *testing.T) {
	payload := []byte(`{"deviceId":"test-001","data":{"tpm":30}}`)
	if IsOrigin(payload) {
		t.Fatal("plain payload must not be detected as an echo")
	}

	marked, err := MarkOrigin(payload)
	if err != nil {
		t.Fatalf("MarkOrigin failed: %v", err)
	}
	if !IsOrigin(marked) {
		t.Fatalf("origin marker not detected: %s", marked)
	}
	if string(payload) != `{"deviceId":"test-001","data":{"tpm":30}}` {
		t.Fatal("MarkOrigin modified the original payload")
	}

	if _, err := MarkOrigin([]byte(`[1,2,3]`)); err == nil {
		t.Fatal("array payload should be rejected")
	}
	if IsOrigin([]byte(`bukan json`)) {
		t.Fatal("non-JSON payload should not be an echo")
	}
}
