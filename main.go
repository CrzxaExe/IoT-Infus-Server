package main

import (
	"fmt"
	"log"
	"net/http"

	"CrzxaExe/infus-server/src/config"
	"CrzxaExe/infus-server/src/constants"
	"CrzxaExe/infus-server/src/handler"
	"CrzxaExe/infus-server/src/service"
)

func main() {
	log.Println("Starting Server")
	configs := config.LoadConfig()

	hub := config.CreateHub()
	database := config.ConnectDatabase(configs)
	dispatcher := service.NewDispatcher(hub, database)

	mqttClient := config.CreateClient(configs, dispatcher)
	dispatcher.AttachMQTT(mqttClient)

	if token := mqttClient.Subscribe(constants.TOPIC_ALL, 1, nil); token.Wait() && token.Error() != nil {
		panic(token.Error())
	}
	log.Println("Subscribe to:", constants.TOPIC_ALL)

	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		handler.ServeWS(hub, dispatcher, w, r)
	})

	http.HandleFunc("/history", func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHistory(dispatcher, w, r)
	})

	log.Fatal(http.ListenAndServe(fmt.Sprintf(":%s", configs.WebsocketPort), nil))
}
