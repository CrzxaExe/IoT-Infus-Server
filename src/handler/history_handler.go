package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"CrzxaExe/infus-server/src/models"
	"CrzxaExe/infus-server/src/service"
)

// ServeHistory handles GET /history for reading historical data from MongoDB.
func ServeHistory(dispatcher *service.Dispatcher, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	query := r.URL.Query()
	label := query.Get("label")
	if label == "" {
		writeAPIError(w, http.StatusBadRequest, "query parameter 'label' is required")
		return
	}

	limit := int64(30)
	if raw := query.Get("limit"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed < 1 || parsed > service.MaxHistoryLimit {
			writeAPIError(w, http.StatusBadRequest, "limit must be between 1 and 200")
			return
		}
		limit = parsed
	}

	result, err := dispatcher.History(label, limit, query.Get("before"), query.Get("after"))
	if err != nil {
		if errors.Is(err, service.ErrInvalidLabel) ||
			errors.Is(err, service.ErrInvalidCursor) ||
			errors.Is(err, service.ErrUnknownCategory) {
			writeAPIError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("[REST] failed to read history %s: %v", label, err)
		writeAPIError(w, http.StatusInternalServerError, "failed to read history")
		return
	}

	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(result); err != nil {
		log.Println("[REST] failed to write history response:", err)
	}
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(models.APIError{Error: message}); err != nil {
		log.Println("[REST] failed to write error response:", err)
	}
}
