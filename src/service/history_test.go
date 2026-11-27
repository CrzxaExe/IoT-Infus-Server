package service

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestDocumentID(t *testing.T) {
	id := bson.NewObjectID()
	raw, err := bson.Marshal(bson.D{
		{Key: "_id", Value: id},
		{Key: "deviceId", Value: "test-001"},
	})
	if err != nil {
		t.Fatalf("failed to build BSON document: %v", err)
	}

	var row bson.M
	if err := bson.Unmarshal(raw, &row); err != nil {
		t.Fatalf("failed to read BSON document: %v", err)
	}

	if got := documentID(row); got != id.Hex() {
		t.Errorf("documentID = %q, want %q", got, id.Hex())
	}
	if got := documentID(bson.M{}); got != "" {
		t.Errorf("documentID for document without _id = %q", got)
	}
}

func TestCollectionForCategory(t *testing.T) {
	tests := map[string]string{
		"data":    "data",
		"ack":     "command",
		"command": "command",
		"error":   "error",
		"notify":  "notify",
		"unknown": "",
	}
	for category, want := range tests {
		if got := collectionForCategory(category); got != want {
			t.Errorf("collectionForCategory(%q) = %q, want %q", category, got, want)
		}
	}
}
