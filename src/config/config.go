package config

import (
	"os"

	"github.com/joho/godotenv"
)

// Struct for configuration file (.env)
type Configuration struct {
	// MQTT broker url
	BrokerUri string

	// MQTT broker port
	BrokerPort string

	// Server Name for MQTT
	// Name of the client(this server)
	ClientName string

	// Database uri
	// This server only using MongoDB
	MongoUri string

	// Websocket port
	WebsocketPort string
}

// Loading configuration from .env.
// It will return the Configuration data.
//
// Stop the server if MongoDB url not been set yet
func LoadConfig() Configuration {
	godotenv.Load()
	var uri string
	if uri = GetEnv("MONGO_URI", ""); uri == "" {
		panic("Mongo URI not found on .env")
	}

	return Configuration{
		BrokerUri:     GetEnv("BROKER_URI", "localhost"),
		BrokerPort:    GetEnv("BROKER_PORT", "1883"),
		ClientName:    GetEnv("CLIENT_NAME", "Infus Server"),
		MongoUri:      uri,
		WebsocketPort: GetEnv("WEBSOCKET_PORT", "8080"),
	}
}

// Get data of key from .env.
//
// If nil, it return the default value
func GetEnv(key string, defaultValue string) string {
	result := os.Getenv(key)
	if result == "" {
		return defaultValue
	}
	return result
}
