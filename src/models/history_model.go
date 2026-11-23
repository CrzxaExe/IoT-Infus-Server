package models

import "go.mongodb.org/mongo-driver/v2/bson"

// HistoryResponse adalah respons endpoint GET /history.
type HistoryResponse struct {
	Label      string   `json:"label"`
	Category   string   `json:"category"`
	Data       []bson.M `json:"data"`
	Limit      int64    `json:"limit"`
	NextCursor string   `json:"nextCursor,omitempty"`
	HasMore    bool     `json:"hasMore"`
}

// APIError adalah format error untuk endpoint REST.
type APIError struct {
	Error string `json:"error"`
}
