package config

import (
	"fmt"
	"log"

	"CrzxaExe/infus-server/src/utils"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// MessageDispatcher dipenuhi oleh service.Dispatcher.
// Interface ini didefinisikan di sini agar paket config tidak mengimpor paket service.
type MessageDispatcher interface {
	Dispatch(label string, payload []byte, fromWS bool) error
}

func CreateClient(configs Configuration, dispatcher MessageDispatcher) mqtt.Client {
	opts := mqtt.NewClientOptions()
	opts.AddBroker(fmt.Sprintf("tcp://%s:%s", configs.BrokerUri, configs.BrokerPort))
	opts.SetClientID(configs.ClientName)

	opts.SetDefaultPublishHandler(func(c mqtt.Client, m mqtt.Message) {
		// Pesan yang dipublish server sendiri sudah diproses di jalur WebSocket.
		if utils.IsOrigin(m.Payload()) {
			log.Printf("[MQTT] abaikan echo dari %s", m.Topic())
			return
		}

		label, ok := utils.TopicToLabel(m.Topic())
		if !ok {
			log.Printf("[MQTT] topic di luar skema: %s", m.Topic())
			return
		}

		if err := dispatcher.Dispatch(label, m.Payload(), false); err != nil {
			log.Printf("[MQTT] gagal memproses %s: %v", m.Topic(), err)
		}
	})

	client := mqtt.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		panic(token.Error())
	}

	log.Println("MQTT connected successfully")

	return client
}
