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

	// Notifikasi yang belum selesai selalu dikirim saat koneksi dibuka,
	// tanpa menunggu client melakukan subscribe.
	sendUnresolvedNotifications(hub, dispatcher, client)

	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			break
		}

		var request models.WSRequest
		if err := json.Unmarshal(payload, &request); err != nil {
			log.Println("Failed to parse websocket:", err)
			sendError(hub, client, "", "payload bukan JSON yang valid")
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
			sendError(hub, client, request.RequestID, "tidak ada label valid untuk disubscribe")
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
			sendError(hub, client, request.RequestID, "tidak ada label valid untuk diunsubscribe")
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
			sendError(hub, client, request.RequestID, fmt.Sprintf("label tidak valid: %s", label))
			return
		}
		if len(request.Data) == 0 || string(request.Data) == "null" {
			sendError(hub, client, request.RequestID, "field data tidak boleh kosong")
			return
		}

		if err := dispatcher.Dispatch(label, request.Data, true); err != nil {
			log.Printf("[WS] gagal publish ke %s: %v", label, err)
			sendError(hub, client, request.RequestID, err.Error())
			return
		}

		sendAck(hub, client, models.WSAck{
			Type:      models.EventPublished,
			RequestID: request.RequestID,
			Label:     label,
		})

	default:
		sendError(hub, client, request.RequestID, fmt.Sprintf("action tidak dikenal: %s", request.Action))
	}
}

// handleLegacy menjaga kompatibilitas dengan format {"type":"set", ...}.
func handleLegacy(hub *config.Hub, dispatcher *service.Dispatcher, client *config.WSClient, payload []byte) {
	var command models.Command[any]
	if err := json.Unmarshal(payload, &command); err != nil || command.Type != "set" {
		log.Println("[WS] pesan tanpa action atau type=set diabaikan")
		sendError(hub, client, "", "action wajib diisi atau gunakan type=set")
		return
	}

	label := constants.LABEL_COMMAND
	if command.DeviceID != "" {
		label = fmt.Sprintf("%s/%s", constants.LABEL_COMMAND, command.DeviceID)
	}

	if err := dispatcher.Dispatch(label, payload, true); err != nil {
		log.Printf("[WS] gagal memproses command lama: %v", err)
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

// sendUnresolvedNotifications mengirim riwayat notifikasi yang belum di-resolve
// langsung ke client yang baru terhubung.
func sendUnresolvedNotifications(hub *config.Hub, dispatcher *service.Dispatcher, client *config.WSClient) {
	notifications, err := dispatcher.UnresolvedNotifications()
	if err != nil {
		log.Printf("[WS] gagal mengambil notifikasi belum selesai: %v", err)
		return
	}

	message, err := json.Marshal(models.WebsocketPayload[[]models.Notification]{
		Type: models.EventNotificationSnapshot,
		Data: notifications,
	})
	if err != nil {
		log.Println("[WS] gagal membuat snapshot notifikasi:", err)
		return
	}
	hub.Deliver(client, message)
}
