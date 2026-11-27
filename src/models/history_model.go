package models

import "go.mongodb.org/mongo-driver/v2/bson"

// HistoryResponse is the response of the GET /history endpoint.
type HistoryResponse struct {
	Label      string   `json:"label"`
	Category   string   `json:"category"`
	Data       []bson.M `json:"data"`
	Limit      int64    `json:"limit"`
	NextCursor string   `json:"nextCursor,omitempty"`
	HasMore    bool     `json:"hasMore"`
}

// APIError is the REST error response format.
type APIError struct {
	Error string `json:"error"`
}
