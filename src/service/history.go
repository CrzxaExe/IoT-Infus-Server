package service

import (
	"errors"
	"fmt"

	"CrzxaExe/infus-server/src/config"
	"CrzxaExe/infus-server/src/constants"
	"CrzxaExe/infus-server/src/models"
	"CrzxaExe/infus-server/src/utils"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// MaxHistoryLimit adalah batas maksimum dokumen per permintaan /history.
const MaxHistoryLimit int64 = 200

var (
	ErrInvalidLabel    = errors.New("invalid label")
	ErrInvalidCursor   = errors.New("invalid cursor")
	ErrUnknownCategory = errors.New("unknown category")
)

// History mengambil dokumen lama dari MongoDB dengan pagination berbasis _id.
// before mengambil dokumen yang lebih lama, after mengambil yang lebih baru.
func (d *Dispatcher) History(label string, limit int64, before string, after string) (*models.HistoryResponse, error) {
	if limit <= 0 {
		limit = 30
	}
	if limit > MaxHistoryLimit {
		limit = MaxHistoryLimit
	}

	if err := utils.ValidateLabel(label, false); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidLabel, err)
	}

	category := utils.LabelCategory(label)
	collection := collectionForCategory(category)
	if collection == "" {
		return nil, fmt.Errorf("%w: %s", ErrUnknownCategory, category)
	}

	filter := bson.D{}
	if device := utils.LabelDevice(label); device != "" {
		filter = append(filter, bson.E{Key: "deviceId", Value: device})
	}
	if before != "" {
		id, err := bson.ObjectIDFromHex(before)
		if err != nil {
			return nil, fmt.Errorf("%w: before=%s", ErrInvalidCursor, before)
		}
		filter = append(filter, bson.E{Key: "_id", Value: bson.D{{Key: "$lt", Value: id}}})
	}
	if after != "" {
		id, err := bson.ObjectIDFromHex(after)
		if err != nil {
			return nil, fmt.Errorf("%w: after=%s", ErrInvalidCursor, after)
		}
		filter = append(filter, bson.E{Key: "_id", Value: bson.D{{Key: "$gt", Value: id}}})
	}

	opts := options.Find().
		SetLimit(limit + 1).
		SetSort(bson.D{{Key: "_id", Value: -1}})

	rows, err := config.FetchData[bson.M](d.database, collection, filter, opts)
	if err != nil {
		return nil, err
	}

	hasMore := int64(len(rows)) > limit
	if hasMore {
		rows = rows[:limit]
	}

	response := &models.HistoryResponse{
		Label:    label,
		Category: category,
		Data:     rows,
		Limit:    limit,
		HasMore:  hasMore,
	}
	if len(rows) > 0 {
		response.NextCursor = documentID(rows[len(rows)-1])
	}
	return response, nil
}

func collectionForCategory(category string) string {
	switch category {
	case constants.LABEL_DATA:
		return "data"
	case constants.LABEL_ACK, constants.LABEL_COMMAND:
		return "command"
	case constants.LABEL_ERROR:
		return "error"
	case constants.LABEL_NOTIFY:
		return "notify"
	default:
		return ""
	}
}

func documentID(row bson.M) string {
	value, ok := row["_id"]
	if !ok {
		return ""
	}

	switch id := value.(type) {
	case bson.ObjectID:
		return id.Hex()
	case string:
		return id
	default:
		return ""
	}
}
