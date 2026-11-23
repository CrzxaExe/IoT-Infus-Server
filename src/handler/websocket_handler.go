package handler

import (
	"CrzxaExe/infus-server/src/config"
	"CrzxaExe/infus-server/src/constants"
	"CrzxaExe/infus-server/src/models"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func ServeWS(hub *config.Hub, mqttClient mqtt.Client, database *mongo.Client, w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("Error while upgrading http:", err)
		return
	}

	defer func() {
		hub.RemoveClient(conn)
		conn.Close()
	}()

	hub.AddClient(conn)

	var (
		payloadData     []models.InfusPayload
		payloadCommands []models.Command[any]
		dataErr         error
		commandsErr     error
	)

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		payloadData, dataErr = config.FetchData[models.InfusPayload](database, "data", bson.D{}, options.Find().SetLimit(30))
	}()

	go func() {
		defer wg.Done()
		payloadCommands, commandsErr = config.FetchData[models.Command[any]](database, "command", bson.D{}, options.Find().SetLimit(30))
	}()

	wg.Wait()

	if dataErr != nil {
		log.Println("Failed to fetch infus data:", dataErr)
		return
	}
	if commandsErr != nil {
		log.Println("Failed to fetch commands:", commandsErr)
		return
	}

	list := models.WebsocketJoinData{
		Data:     payloadData,
		Commands: payloadCommands,
	}
	payload := models.WebsocketPayload[models.WebsocketJoinData]{
		Type: "collected",
		Data: list,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		log.Println("Failed to parse websocket:", err)
		return
	}
	conn.WriteMessage(websocket.TextMessage, data)

	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			break
		}

		var msg models.Command[any]
		if err := json.Unmarshal(payload, &msg); err != nil {
			log.Println("Failed to parse Webscoket:", err)
			continue
		}

		// Add default value
		msg.Timestamp = time.Now().String()
		msg.IsSuccess = false
		msg.ID = bson.NewObjectID()

		if msg.Type == "set" {
			topic := fmt.Sprintf("%s/command", constants.TOPIC)

			result, err := config.InsertOne(database, "command", msg)
			if err != nil || result.InsertedID == nil {
				log.Fatal("Failed to save into database:", err)
				continue
			}

			mqttClient.Publish(topic, 1, false, msg)
			log.Printf("WS > %s\n", fmt.Sprint(msg))
		}
	}
}
