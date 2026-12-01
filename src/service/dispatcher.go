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

// Dispatcher is the shared pipeline for messages from MQTT and WebSocket publishes.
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

// AttachMQTT is called after the MQTT client has been created.
func (d *Dispatcher) AttachMQTT(client mqtt.Client) {
	d.mqttClient = client
}

// Dispatch processes a payload according to its label category.
// fromWS = true means the message came from a WebSocket client publish and
// must also be forwarded to the MQTT broker.
func (d *Dispatcher) Dispatch(label string, payload []byte, fromWS bool) error {
	if err := utils.ValidateLabel(label, false); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidLabel, err)
	}

	category := utils.LabelCategory(label)
	var eventType string
	var eventData any

	// Error and notification events are critical: they are sent to all clients
	// regardless of subscribed labels.
	broadcastAll := false

	switch category {
	case constants.LABEL_DATA:
		data, err := utils.ParseInto[models.InfusPayload](payload)
		if err != nil {
			return fmt.Errorf("failed to parse infusion data: %w", err)
		}
		data.Timestamp = time.Now().String()

		if _, err := config.InsertOne(d.database, "data", data); err != nil {
			return fmt.Errorf("failed to store infusion data: %w", err)
		}
		eventType = models.EventData
		eventData = *data

	case constants.LABEL_ACK:
		ack, err := utils.ParseInto[models.Acknowlegdement](payload)
		if err != nil {
			return fmt.Errorf("failed to parse acknowledgement: %w", err)
		}

		objectID, err := bson.ObjectIDFromHex(ack.CommandID)
		if err != nil {
			return fmt.Errorf("commandId is not a valid ObjectID: %w", err)
		}

		command := config.FindOne[models.Command[any]](
			d.database,
			"command",
			bson.D{{Key: "_id", Value: objectID}},
		)
		if command == nil {
			return fmt.Errorf("command not found: %s", ack.CommandID)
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
			return fmt.Errorf("failed to update command: %w", err)
		}

		command.IsSuccess = true
		command.SuccessTimestamp = successTimestamp
		eventType = models.EventAcknowledgement
		eventData = *command

	case constants.LABEL_COMMAND:
		command, err := utils.ParseInto[models.Command[any]](payload)
		if err != nil {
			return fmt.Errorf("failed to parse command: %w", err)
		}
		if command.ID.IsZero() {
			command.ID = bson.NewObjectID()
		}
		command.Timestamp = time.Now().String()
		command.IsSuccess = false

		if _, err := config.InsertOne(d.database, "command", command); err != nil {
			return fmt.Errorf("failed to store command: %w", err)
		}
		eventType = models.EventCommand
		eventData = *command

	case constants.LABEL_ERROR:
		message, err := utils.ParseInto[models.ErrorMessage](payload)
		if err != nil {
			return fmt.Errorf("failed to parse error message: %w", err)
		}
		message.Timestamp = time.Now().String()

		if _, err := config.InsertOne(d.database, "error", message); err != nil {
			return fmt.Errorf("failed to store error message: %w", err)
		}
		eventType = models.EventDeviceError
		eventData = *message
		broadcastAll = true

	case constants.LABEL_NOTIFY:
		notification, err := utils.ParseInto[models.Notification](payload)
		if err != nil {
			return fmt.Errorf("failed to parse notification: %w", err)
		}
		if notification.Level == "" {
			notification.Level = constants.NOTIFY_LEVEL_LOW
		}
		notification.Timestamp = time.Now().String()

		if _, err := config.InsertOne(d.database, "notify", notification); err != nil {
			return fmt.Errorf("failed to store notification: %w", err)
		}
		eventType = models.EventNotification
		eventData = *notification
		broadcastAll = true

	default:
		return fmt.Errorf("unknown label category: %s", category)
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
		return fmt.Errorf("failed to build websocket event: %w", err)
	}

	var delivered int
	if broadcastAll {
		delivered = d.hub.BroadcastAll(message)
		log.Printf("[Dispatcher] %s > %s (broadcast to %d clients)", eventType, label, delivered)
	} else {
		delivered = d.hub.Publish(label, message)
		log.Printf("[Dispatcher] %s > %s (%d subscribers)", eventType, label, delivered)
	}
	return nil
}

func (d *Dispatcher) publishMQTT(label string, payload []byte) error {
	if d.mqttClient == nil {
		return fmt.Errorf("MQTT client is not connected")
	}

	outgoing, err := utils.MarkOrigin(payload)
	if err != nil {
		return fmt.Errorf("publish payload must be a JSON object: %w", err)
	}

	topic := utils.LabelToTopic(label)
	if utils.LabelCategory(label) == constants.LABEL_COMMAND {
		topic = utils.LabelToTopic(constants.LABEL_COMMAND)
	}

	token := d.mqttClient.Publish(topic, 1, false, outgoing)
	token.Wait()
	if err := token.Error(); err != nil {
		return fmt.Errorf("failed to publish to MQTT: %w", err)
	}
	return nil
}

// Snapshot fetches the latest documents for each subscribed label.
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
					log.Printf("[Snapshot] failed to fetch %s: %v", category, err)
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
			log.Printf("[Snapshot] failed to fetch %s: %v", label, err)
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
		return nil, fmt.Errorf("unknown label category: %s", category)
	}
}
