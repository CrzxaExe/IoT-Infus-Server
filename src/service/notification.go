package service

import (
	"CrzxaExe/infus-server/src/config"
	"CrzxaExe/infus-server/src/models"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// UnresolvedNotifications mengambil semua notifikasi yang belum ditandai selesai.
// Dokumen lama yang belum memiliki field isResolved ikut terambil karena $ne: true
// juga mencocokkan field yang tidak ada.
func (d *Dispatcher) UnresolvedNotifications() ([]models.Notification, error) {
	filter := bson.D{{Key: "isResolved", Value: bson.D{{Key: "$ne", Value: true}}}}
	opts := options.Find().SetSort(bson.D{{Key: "_id", Value: -1}})

	return config.FetchData[models.Notification](d.database, "notify", filter, opts)
}
