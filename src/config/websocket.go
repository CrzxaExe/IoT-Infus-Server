package config

import (
	"log"
	"sort"
	"sync"
	"time"

	"CrzxaExe/infus-server/src/utils"

	"github.com/gorilla/websocket"
)

const (
	// clientSendBuffer sets how many messages can be queued per client.
	clientSendBuffer int = 64

	writeWait  time.Duration = 10 * time.Second
	pingPeriod time.Duration = 30 * time.Second
)

// WSClient holds a WebSocket connection, its outbound queue, and subscribed labels.
type WSClient struct {
	Conn   *websocket.Conn
	send   chan []byte
	labels map[string]bool
}

// Hub routes messages to clients by label instead of to every client.
type Hub struct {
	mu      sync.RWMutex
	clients map[*WSClient]bool
	byLabel map[string]map[*WSClient]bool
}

func CreateHub() *Hub {
	return &Hub{
		clients: make(map[*WSClient]bool),
		byLabel: make(map[string]map[*WSClient]bool),
	}
}

// AddClient registers a new connection and returns its client wrapper.
func (h *Hub) AddClient(conn *websocket.Conn) *WSClient {
	client := &WSClient{
		Conn:   conn,
		send:   make(chan []byte, clientSendBuffer),
		labels: make(map[string]bool),
	}

	h.mu.Lock()
	h.clients[client] = true
	h.mu.Unlock()

	return client
}

// RemoveClient removes a client from the label index and the active set.
func (h *Hub) RemoveClient(client *WSClient) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if !h.clients[client] {
		return
	}
	delete(h.clients, client)

	for label := range client.labels {
		subscribers := h.byLabel[label]
		if subscribers == nil {
			continue
		}
		delete(subscribers, client)
		if len(subscribers) == 0 {
			delete(h.byLabel, label)
		}
	}
	client.labels = make(map[string]bool)
}

// Subscribe adds label patterns for a client.
func (h *Hub) Subscribe(client *WSClient, labels []string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, label := range labels {
		if client.labels[label] {
			continue
		}
		client.labels[label] = true

		if h.byLabel[label] == nil {
			h.byLabel[label] = make(map[*WSClient]bool)
		}
		h.byLabel[label][client] = true
	}
}

// Unsubscribe removes label patterns from a client.
func (h *Hub) Unsubscribe(client *WSClient, labels []string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, label := range labels {
		if !client.labels[label] {
			continue
		}
		delete(client.labels, label)

		subscribers := h.byLabel[label]
		if subscribers == nil {
			continue
		}
		delete(subscribers, client)
		if len(subscribers) == 0 {
			delete(h.byLabel, label)
		}
	}
}

// Labels returns a sorted copy of a client's label patterns.
func (h *Hub) Labels(client *WSClient) []string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	result := make([]string, 0, len(client.labels))
	for label := range client.labels {
		result = append(result, label)
	}
	sort.Strings(result)
	return result
}

// Publish sends a message to all clients whose subscription patterns match the label.
// It returns the number of clients that received the message.
func (h *Hub) Publish(label string, message []byte) int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	delivered := 0
	for pattern, subscribers := range h.byLabel {
		if !utils.MatchLabel(pattern, label) {
			continue
		}
		for client := range subscribers {
			client.enqueue(message)
			delivered++
		}
	}
	return delivered
}

// BroadcastAll sends a message to every active client regardless of subscriptions.
// It is used for critical events such as errors and notifications.
func (h *Hub) BroadcastAll(message []byte) int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for client := range h.clients {
		client.enqueue(message)
	}
	return len(h.clients)
}

// Deliver sends a message directly to one client (used for ACKs).
func (h *Hub) Deliver(client *WSClient, message []byte) {
	h.mu.RLock()
	active := h.clients[client]
	h.mu.RUnlock()

	if active {
		client.enqueue(message)
	}
}

func (c *WSClient) enqueue(message []byte) {
	select {
	case c.send <- message:
	default:
		log.Printf("WS client %s: send buffer full, dropping message", c.Conn.RemoteAddr())
	}
}

// WritePump writes outbound messages from a dedicated goroutine so a slow client
// does not block the MQTT path. Pings are sent periodically to keep the connection alive.
func (c *WSClient) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	defer c.Conn.Close()

	for {
		select {
		case message, ok := <-c.send:
			if !ok {
				return
			}
			if err := c.Conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return
			}
			if err := c.Conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		case <-ticker.C:
			if err := c.Conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return
			}
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
