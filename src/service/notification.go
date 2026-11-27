package service

import (
	"CrzxaExe/infus-server/src/config"
	"CrzxaExe/infus-server/src/models"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// UnresolvedNotifications fetches all notifications not yet marked as resolved.
// Legacy documents without an isResolved field are included because $ne: true
// also matches missing fields.
func (d *Dispatcher) UnresolvedNotifications() ([]models.Notification, error) {
	filter := bson.D{{Key: "isResolved", Value: bson.D{{Key: "$ne", Value: true}}}}
	opts := options.Find().SetSort(bson.D{{Key: "_id", Value: -1}})

	return config.FetchData[models.Notification](d.database, "notify", filter, opts)
}
