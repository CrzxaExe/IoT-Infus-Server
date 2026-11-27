package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"CrzxaExe/infus-server/src/config"
	"CrzxaExe/infus-server/src/constants"
	"CrzxaExe/infus-server/src/models"
	"CrzxaExe/infus-server/src/service"
	"CrzxaExe/infus-server/src/utils"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func ServeWS(hub *config.Hub, dispatcher *service.Dispatcher, w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("Error while upgrading http:", err)
		return
	}

	client := hub.AddClient(conn)
	defer hub.RemoveClient(client)

	go client.WritePump()

	// Unresolved notifications are always sent when a connection opens,
	// without waiting for the client to subscribe.
	sendUnresolvedNotifications(hub, dispatcher, client)

	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			break
		}

		var request models.WSRequest
		if err := json.Unmarshal(payload, &request); err != nil {
			log.Println("Failed to parse websocket:", err)
			sendError(hub, client, "", "payload is not valid JSON")
			continue
		}

		if request.Action != "" {
			handleAction(hub, dispatcher, client, request)
			continue
		}

		handleLegacy(hub, dispatcher, client, payload)
	}
}

func handleAction(hub *config.Hub, dispatcher *service.Dispatcher, client *config.WSClient, request models.WSRequest) {
	switch request.Action {
	case models.ActionSubscribe:
		labels := filterLabels(request.Labels, true)
		if len(labels) == 0 {
			sendError(hub, client, request.RequestID, "no valid labels to subscribe to")
			return
		}

		hub.Subscribe(client, labels)
		ack := models.WSAck{
			Type:      models.EventSubscribed,
			RequestID: request.RequestID,
			Labels:    labels,
		}
		if request.Replay == nil || *request.Replay {
			ack.Data = dispatcher.Snapshot(labels)
		}
		sendAck(hub, client, ack)

	case models.ActionUnsubscribe:
		labels := filterLabels(request.Labels, true)
		if len(labels) == 0 {
			sendError(hub, client, request.RequestID, "no valid labels to unsubscribe from")
			return
		}

		hub.Unsubscribe(client, labels)
		sendAck(hub, client, models.WSAck{
			Type:      models.EventUnsubscribed,
			RequestID: request.RequestID,
			Labels:    labels,
		})

	case models.ActionPublish:
		label := request.Label
		if err := utils.ValidateLabel(label, false); err != nil {
			sendError(hub, client, request.RequestID, fmt.Sprintf("invalid label: %s", label))
			return
		}
		if len(request.Data) == 0 || string(request.Data) == "null" {
			sendError(hub, client, request.RequestID, "data field must not be empty")
			return
		}

		if err := dispatcher.Dispatch(label, request.Data, true); err != nil {
			log.Printf("[WS] failed to publish to %s: %v", label, err)
			sendError(hub, client, request.RequestID, err.Error())
			return
		}

		sendAck(hub, client, models.WSAck{
			Type:      models.EventPublished,
			RequestID: request.RequestID,
			Label:     label,
		})

	default:
		sendError(hub, client, request.RequestID, fmt.Sprintf("unknown action: %s", request.Action))
	}
}

// handleLegacy keeps compatibility with the {"type":"set", ...} format.
func handleLegacy(hub *config.Hub, dispatcher *service.Dispatcher, client *config.WSClient, payload []byte) {
	var command models.Command[any]
	if err := json.Unmarshal(payload, &command); err != nil || command.Type != "set" {
		log.Println("[WS] message without action or type=set ignored")
		sendError(hub, client, "", "action is required or use type=set")
		return
	}

	label := constants.LABEL_COMMAND
	if command.DeviceID != "" {
		label = fmt.Sprintf("%s/%s", constants.LABEL_COMMAND, command.DeviceID)
	}

	if err := dispatcher.Dispatch(label, payload, true); err != nil {
		log.Printf("[WS] failed to process legacy command: %v", err)
		sendError(hub, client, "", err.Error())
		return
	}

	sendAck(hub, client, models.WSAck{
		Type:  models.EventPublished,
		Label: label,
	})
}

func filterLabels(labels []string, allowWildcard bool) []string {
	result := make([]string, 0, len(labels))
	for _, label := range labels {
		if err := utils.ValidateLabel(label, allowWildcard); err != nil {
			continue
		}
		result = append(result, label)
	}
	return result
}

func sendAck(hub *config.Hub, client *config.WSClient, ack models.WSAck) {
	message, err := json.Marshal(ack)
	if err != nil {
		log.Println("Failed to marshal websocket ack:", err)
		return
	}
	hub.Deliver(client, message)
}

func sendError(hub *config.Hub, client *config.WSClient, requestID string, message string) {
	sendAck(hub, client, models.WSAck{
		Type:      models.EventError,
		RequestID: requestID,
		Message:   message,
	})
}

// sendUnresolvedNotifications sends unresolved notifications directly to a newly connected client.
func sendUnresolvedNotifications(hub *config.Hub, dispatcher *service.Dispatcher, client *config.WSClient) {
	notifications, err := dispatcher.UnresolvedNotifications()
	if err != nil {
		log.Printf("[WS] failed to fetch unresolved notifications: %v", err)
		return
	}

	message, err := json.Marshal(models.WebsocketPayload[[]models.Notification]{
		Type: models.EventNotificationSnapshot,
		Data: notifications,
	})
	if err != nil {
		log.Println("[WS] failed to build notification snapshot:", err)
		return
	}
	hub.Deliver(client, message)
}
