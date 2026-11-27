package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"CrzxaExe/infus-server/src/models"
	"CrzxaExe/infus-server/src/service"
)

func decodeAPIError(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var response models.APIError
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("response is not JSON: %q", recorder.Body.String())
	}
	return response.Error
}

func TestServeHistoryValidatesRequest(t *testing.T) {
	dispatcher := service.NewDispatcher(nil, nil)

	tests := []struct {
		name       string
		method     string
		target     string
		wantStatus int
	}{
		{"wrong method", http.MethodPost, "/history?label=data/test-001", http.StatusMethodNotAllowed},
		{"missing label", http.MethodGet, "/history", http.StatusBadRequest},
		{"invalid limit", http.MethodGet, "/history?label=data/test-001&limit=abc", http.StatusBadRequest},
		{"limit too large", http.MethodGet, "/history?label=data/test-001&limit=201", http.StatusBadRequest},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(test.method, test.target, nil)
			ServeHistory(dispatcher, recorder, request)

			if recorder.Code != test.wantStatus {
				t.Errorf("status = %d, want %d", recorder.Code, test.wantStatus)
			}
			if message := decodeAPIError(t, recorder); message == "" {
				t.Error("error message must not be empty")
			}
		})
	}
}
