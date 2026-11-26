package service

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"CrzxaExe/infus-server/src/config"
	"CrzxaExe/infus-server/src/constants"
	"CrzxaExe/infus-server/src/models"
	"CrzxaExe/infus-server/src/utils"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const snapshotLimit int64 = 30

// Dispatcher adalah pipeline bersama untuk pesan dari MQTT maupun publish WebSocket.
type Dispatcher struct {
	hub        *config.Hub
	database   *mongo.Client
	mqttClient mqtt.Client
}

func NewDispatcher(hub *config.Hub, database *mongo.Client) *Dispatcher {
	return &Dispatcher{
		hub:      hub,
		database: database,
	}
}

// AttachMQTT dipanggil setelah klien MQTT berhasil dibuat.
func (d *Dispatcher) AttachMQTT(client mqtt.Client) {
	d.mqttClient = client
}

// Dispatch memproses payload sesuai kategori label.
// fromWS = true menandakan pesan berasal dari publish klien WebSocket sehingga
// harus diteruskan juga ke broker MQTT.
func (d *Dispatcher) Dispatch(label string, payload []byte, fromWS bool) error {
	if err := utils.ValidateLabel(label, false); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidLabel, err)
	}

	category := utils.LabelCategory(label)
	var eventType string
	var eventData any

	// Error dan notification bersifat kritikal: dikirim ke semua klien
	// tanpa memperhatikan label yang disubscribe.
	broadcastAll := false

	switch category {
	case constants.LABEL_DATA:
		data, err := utils.ParseInto[models.InfusPayload](payload)
		if err != nil {
			return fmt.Errorf("gagal parse data infus: %w", err)
		}
		data.Timestamp = time.Now().String()

		if _, err := config.InsertOne(d.database, "data", data); err != nil {
			return fmt.Errorf("gagal menyimpan data infus: %w", err)
		}
		eventType = models.EventData
		eventData = *data

	case constants.LABEL_ACK:
		ack, err := utils.ParseInto[models.Acknowlegdement](payload)
		if err != nil {
			return fmt.Errorf("gagal parse acknowledgement: %w", err)
		}

		objectID, err := bson.ObjectIDFromHex(ack.CommandID)
		if err != nil {
			return fmt.Errorf("commandId bukan ObjectID yang valid: %w", err)
		}

		command := config.FindOne[models.Command[any]](
			d.database,
			"command",
			bson.D{{Key: "_id", Value: objectID}},
		)
		if command == nil {
			return fmt.Errorf("command tidak ditemukan: %s", ack.CommandID)
		}

		successTimestamp := time.Now().String()
		update := bson.D{{Key: "$set", Value: bson.D{
			{Key: "isSuccess", Value: true},
			{Key: "successTimestamp", Value: successTimestamp},
		}}}
		if _, err := config.UpdateOne(
			d.database,
			"command",
			bson.D{{Key: "_id", Value: command.ID}},
			update,
		); err != nil {
			return fmt.Errorf("gagal memperbarui command: %w", err)
		}

		command.IsSuccess = true
		command.SuccessTimestamp = successTimestamp
		eventType = models.EventAcknowledgement
		eventData = *command

	case constants.LABEL_COMMAND:
		command, err := utils.ParseInto[models.Command[any]](payload)
		if err != nil {
			return fmt.Errorf("gagal parse command: %w", err)
		}
		if command.ID.IsZero() {
			command.ID = bson.NewObjectID()
		}
		command.Timestamp = time.Now().String()
		command.IsSuccess = false

		if _, err := config.InsertOne(d.database, "command", command); err != nil {
			return fmt.Errorf("gagal menyimpan command: %w", err)
		}
		eventType = models.EventCommand
		eventData = *command

	case constants.LABEL_ERROR:
		message, err := utils.ParseInto[models.ErrorMessage](payload)
		if err != nil {
			return fmt.Errorf("gagal parse error message: %w", err)
		}
		message.Timestamp = time.Now().String()

		if _, err := config.InsertOne(d.database, "error", message); err != nil {
			return fmt.Errorf("gagal menyimpan error message: %w", err)
		}
		eventType = models.EventDeviceError
		eventData = *message
		broadcastAll = true

	case constants.LABEL_NOTIFY:
		notification, err := utils.ParseInto[models.Notification](payload)
		if err != nil {
			return fmt.Errorf("gagal parse notification: %w", err)
		}
		if notification.Level == "" {
			notification.Level = constants.NOTIFY_LEVEL_LOW
		}
		notification.Timestamp = time.Now().String()

		if _, err := config.InsertOne(d.database, "notify", notification); err != nil {
			return fmt.Errorf("gagal menyimpan notification: %w", err)
		}
		eventType = models.EventNotification
		eventData = *notification
		broadcastAll = true

	default:
		return fmt.Errorf("kategori label tidak dikenal: %s", category)
	}

	if fromWS {
		if err := d.publishMQTT(label, payload); err != nil {
			return err
		}
	}

	message, err := json.Marshal(models.WebsocketPayload[any]{
		Type: eventType,
		Data: eventData,
	})
	if err != nil {
		return fmt.Errorf("gagal membuat event websocket: %w", err)
	}

	var delivered int
	if broadcastAll {
		delivered = d.hub.BroadcastAll(message)
		log.Printf("[Dispatcher] %s > %s (broadcast ke %d klien)", eventType, label, delivered)
	} else {
		delivered = d.hub.Publish(label, message)
		log.Printf("[Dispatcher] %s > %s (%d subscriber)", eventType, label, delivered)
	}
	return nil
}

func (d *Dispatcher) publishMQTT(label string, payload []byte) error {
	if d.mqttClient == nil {
		return fmt.Errorf("klien MQTT belum terhubung")
	}

	outgoing, err := utils.MarkOrigin(payload)
	if err != nil {
		return fmt.Errorf("payload publish harus objek JSON: %w", err)
	}

	token := d.mqttClient.Publish(utils.LabelToTopic(label), 1, false, outgoing)
	token.Wait()
	if err := token.Error(); err != nil {
		return fmt.Errorf("gagal publish ke MQTT: %w", err)
	}
	return nil
}

// Snapshot mengambil dokumen terakhir untuk tiap label yang disubscribe.
func (d *Dispatcher) Snapshot(labels []string) models.WSSnapshot {
	snapshot := make(models.WSSnapshot)

	for _, label := range labels {
		if err := utils.ValidateLabel(label, true); err != nil {
			continue
		}

		if label == "#" {
			grouped := make(map[string]any)
			for _, category := range []string{
				constants.LABEL_DATA,
				constants.LABEL_COMMAND,
				constants.LABEL_ERROR,
				constants.LABEL_NOTIFY,
			} {
				rows, err := d.fetchCategory(category, bson.D{})
				if err != nil {
					log.Printf("[Snapshot] gagal mengambil %s: %v", category, err)
					continue
				}
				grouped[category] = rows
			}
			snapshot[label] = grouped
			continue
		}

		filter := bson.D{}
		if device := utils.LabelDevice(label); device != "" && device != "+" && device != "#" {
			filter = bson.D{{Key: "deviceId", Value: device}}
		}

		rows, err := d.fetchCategory(utils.LabelCategory(label), filter)
		if err != nil {
			log.Printf("[Snapshot] gagal mengambil %s: %v", label, err)
			continue
		}
		snapshot[label] = rows
	}

	return snapshot
}

func (d *Dispatcher) fetchCategory(category string, filter bson.D) (any, error) {
	opts := options.Find().
		SetLimit(snapshotLimit).
		SetSort(bson.D{{Key: "_id", Value: -1}})

	switch category {
	case constants.LABEL_DATA:
		return config.FetchData[models.InfusPayload](d.database, "data", filter, opts)
	case constants.LABEL_ACK, constants.LABEL_COMMAND:
		return config.FetchData[models.Command[any]](d.database, "command", filter, opts)
	case constants.LABEL_ERROR:
		return config.FetchData[models.ErrorMessage](d.database, "error", filter, opts)
	case constants.LABEL_NOTIFY:
		return config.FetchData[models.Notification](d.database, "notify", filter, opts)
	default:
		return nil, fmt.Errorf("kategori label tidak dikenal: %s", category)
	}
}
