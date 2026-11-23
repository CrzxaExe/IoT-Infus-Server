package config

import (
	"CrzxaExe/infus-server/src/models"
	"CrzxaExe/infus-server/src/utils"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func CreateClient(configs Configuration, hub *Hub, database *mongo.Client) mqtt.Client {
	opts := mqtt.NewClientOptions()
	opts.AddBroker(fmt.Sprintf("tcp://%s:%s", configs.BrokerUri, configs.BrokerPort))
	opts.SetClientID(configs.ClientName)

	opts.SetDefaultPublishHandler(func(c mqtt.Client, m mqtt.Message) {
		splited := strings.Split(m.Topic(), "/")
		log.Println(splited)

		switch splited[2] {
		case "data":
			data, err := utils.ParseInto[models.InfusPayload](m.Payload())
			if err != nil {
				log.Println("Failed to parse json from MQTT:", err)
				return
			}
			data.Timestamp = time.Now().String()

			msg := models.WebsocketPayload[models.InfusPayload]{
				Type: "data",
				Data: *data,
			}
			_, err = InsertOne(database, "data", data)
			if err != nil {
				log.Println("Failed to insert data:", err)
				return
			}

			log.Printf("[Data] %s> %s", m.Topic(), m.Payload())
			broadcastBytes, _ := json.Marshal(msg)
			hub.Broadcast <- broadcastBytes
			break

		case "ack":
			data, err := utils.ParseInto[models.Acknowlegdement](m.Payload())
			if err != nil {
				log.Println("Failed to parse json from MQTT:", err)
				return
			}

			command := FindOne[models.Command[any]](database, "command", bson.D{{Key: "_id", Value: data.CommandID}})
			if command == nil {
				log.Println("Command not found")
				return
			}

			command.IsSuccess = true
			command.SuccessTimestamp = time.Now().String()
			_, err = UpdateOne(database, "command", bson.D{{Key: "_id", Value: command.ID}}, command)
			if err != nil {
				log.Println("Command not found")
				return
			}

			msg := models.WebsocketPayload[models.Command[any]]{
				Type: "acknowledgement",
				Data: *command,
			}

			log.Printf("[Ack] Command: %+v", command)
			broadcastBytes, _ := json.Marshal(msg)
			hub.Broadcast <- broadcastBytes

			break

		case "error":
			fmt.Println("error")
			break
		}
	})

	client := mqtt.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		panic(token.Error())
	}

	log.Println("MQTT connected successfully")

	return client
}
