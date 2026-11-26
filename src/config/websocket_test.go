package config

import "testing"

func newTestClient(hub *Hub) *WSClient {
	return hub.AddClient(nil)
}

func nextMessage(client *WSClient) []byte {
	select {
	case message := <-client.send:
		return message
	default:
		return nil
	}
}

func TestHubPublishByLabel(t *testing.T) {
	hub := CreateHub()
	dataClient := newTestClient(hub)
	ackClient := newTestClient(hub)

	hub.Subscribe(dataClient, []string{"data/#"})
	hub.Subscribe(ackClient, []string{"ack/#"})

	if got := hub.Publish("data/test-001", []byte("data")); got != 1 {
		t.Fatalf("Publish data = %d penerima, ingin 1", got)
	}
	if message := nextMessage(dataClient); string(message) != "data" {
		t.Errorf("klien data menerima %q", message)
	}
	if message := nextMessage(ackClient); message != nil {
		t.Errorf("klien ack tidak boleh menerima pesan, dapat %q", message)
	}

	if got := hub.Publish("ack/test-001", []byte("ack")); got != 1 {
		t.Fatalf("Publish ack = %d penerima, ingin 1", got)
	}
	if message := nextMessage(ackClient); string(message) != "ack" {
		t.Errorf("klien ack menerima %q", message)
	}
}

func TestHubWildcardAndExactLabel(t *testing.T) {
	hub := CreateHub()
	exact := newTestClient(hub)
	wildcard := newTestClient(hub)
	all := newTestClient(hub)

	hub.Subscribe(exact, []string{"data"})
	hub.Subscribe(wildcard, []string{"data/+"})
	hub.Subscribe(all, []string{"#"})

	if got := hub.Publish("data", []byte("a")); got != 2 {
		t.Errorf("Publish data = %d penerima, ingin 2", got)
	}
	if got := hub.Publish("data/test-001", []byte("b")); got != 2 {
		t.Errorf("Publish data/test-001 = %d penerima, ingin 2", got)
	}
	if got := hub.Publish("error/test-001", []byte("c")); got != 1 {
		t.Errorf("Publish error/test-001 = %d penerima, ingin 1", got)
	}

	if message := nextMessage(exact); string(message) != "a" {
		t.Errorf("klien exact menerima %q, ingin a", message)
	}
	if message := nextMessage(wildcard); string(message) != "b" {
		t.Errorf("klien wildcard menerima %q, ingin b", message)
	}
	if message := nextMessage(all); string(message) != "a" {
		t.Errorf("klien all menerima %q, ingin a", message)
	}
	if message := nextMessage(all); string(message) != "b" {
		t.Errorf("klien all menerima %q, ingin b", message)
	}
	if message := nextMessage(all); string(message) != "c" {
		t.Errorf("klien all menerima %q, ingin c", message)
	}
}

func TestHubBroadcastAll(t *testing.T) {
	hub := CreateHub()
	subscribed := newTestClient(hub)
	unsubscribed := newTestClient(hub)

	hub.Subscribe(subscribed, []string{"data/#"})

	if got := hub.BroadcastAll([]byte("critical")); got != 2 {
		t.Fatalf("BroadcastAll = %d penerima, ingin 2", got)
	}
	if message := nextMessage(subscribed); string(message) != "critical" {
		t.Errorf("klien subscribed menerima %q", message)
	}
	if message := nextMessage(unsubscribed); string(message) != "critical" {
		t.Errorf("klien tanpa subscribe menerima %q", message)
	}
}

func TestHubUnsubscribeAndRemove(t *testing.T) {
	hub := CreateHub()
	client := newTestClient(hub)

	hub.Subscribe(client, []string{"data/#", "ack/#"})
	hub.Unsubscribe(client, []string{"data/#"})

	labels := hub.Labels(client)
	if len(labels) != 1 || labels[0] != "ack/#" {
		t.Fatalf("Labels setelah unsubscribe = %v", labels)
	}
	if got := hub.Publish("data/test-001", []byte("data")); got != 0 {
		t.Errorf("klien masih menerima data setelah unsubscribe: %d", got)
	}
	if got := hub.Publish("ack/test-001", []byte("ack")); got != 1 {
		t.Errorf("klien tidak menerima ack: %d", got)
	}

	hub.RemoveClient(client)
	if got := hub.Publish("ack/test-001", []byte("ack")); got != 0 {
		t.Errorf("klien masih terdaftar setelah RemoveClient: %d", got)
	}
}
