package config

import (
	"fmt"
	"log"

	"CrzxaExe/infus-server/src/utils"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// MessageDispatcher is implemented by service.Dispatcher.
// The interface lives here so package config does not need to import package service.
type MessageDispatcher interface {
	Dispatch(label string, payload []byte, fromWS bool) error
}

func CreateClient(configs Configuration, dispatcher MessageDispatcher) mqtt.Client {
	opts := mqtt.NewClientOptions()
	opts.AddBroker(fmt.Sprintf("tcp://%s:%s", configs.BrokerUri, configs.BrokerPort))
	opts.SetClientID(configs.ClientName)

	opts.SetDefaultPublishHandler(func(c mqtt.Client, m mqtt.Message) {
		// Messages published by the server are already handled on the WebSocket path.
		if utils.IsOrigin(m.Payload()) {
			log.Printf("[MQTT] ignoring echo from %s", m.Topic())
			return
		}

		label, ok := utils.TopicToLabel(m.Topic())
		if !ok {
			log.Printf("[MQTT] topic outside expected scheme: %s", m.Topic())
			return
		}

		if err := dispatcher.Dispatch(label, m.Payload(), false); err != nil {
			log.Printf("[MQTT] failed to process %s: %v", m.Topic(), err)
		}
	})

	client := mqtt.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		panic(token.Error())
	}

	log.Println("MQTT connected successfully")

	return client
}
