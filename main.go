package main

import (
	"fmt"
	"log"
	"net/http"

	"CrzxaExe/infus-server/src/config"
	"CrzxaExe/infus-server/src/constants"
	"CrzxaExe/infus-server/src/handler"
)

func main() {
	log.Println("Starting Server")
	configs := config.LoadConfig()

	hub := config.CreateHub()
	database := config.ConnectDatabase(configs)
	go hub.Run()

	mqttClient := config.CreateClient(configs, hub, database)

	for _, topic := range constants.TOPIC_SUBSCRIBE {
		fullTopic := fmt.Sprintf("%s/%s/#", constants.TOPIC, topic)
		mqttClient.Subscribe(fullTopic, 1, nil)
		fmt.Println("Subscribe to:", fullTopic)
	}

	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		handler.ServeWS(hub, mqttClient, database, w, r)
	})

	log.Fatal(http.ListenAndServe(fmt.Sprintf(":%s", configs.WebsocketPort), nil))
}
