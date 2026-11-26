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
	// clientSendBuffer menentukan jumlah pesan yang bisa antre per klien.
	clientSendBuffer int = 64

	writeWait  time.Duration = 10 * time.Second
	pingPeriod time.Duration = 30 * time.Second
)

// WSClient menyimpan koneksi WebSocket, antrean keluar, dan daftar label yang disubscribe.
type WSClient struct {
	Conn   *websocket.Conn
	send   chan []byte
	labels map[string]bool
}

// Hub merutekan pesan ke klien berdasarkan label, bukan ke semua klien.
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

// AddClient mendaftarkan koneksi baru dan mengembalikan wrapper klien.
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

// RemoveClient menghapus klien dari indeks label dan dari daftar aktif.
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

// Subscribe menambahkan pola label untuk sebuah klien.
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

// Unsubscribe menghapus pola label untuk sebuah klien.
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

// Labels mengembalikan salinan daftar label klien secara terurut.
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

// Publish mengirim pesan ke semua klien yang pola subscribe-nya cocok dengan label.
// Mengembalikan jumlah klien yang menerima pesan.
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

// BroadcastAll mengirim pesan ke semua klien aktif tanpa melihat subscribe.
// Dipakai untuk pesan kritikal seperti error dan notification.
func (h *Hub) BroadcastAll(message []byte) int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for client := range h.clients {
		client.enqueue(message)
	}
	return len(h.clients)
}

// Deliver mengirim pesan langsung ke satu klien (dipakai untuk ACK).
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

// WritePump menulis pesan keluar dari goroutine khusus agar client lambat
// tidak memblokir jalur MQTT. Ping juga dikirim berkala untuk menjaga koneksi.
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
