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
		t.Fatalf("Publish data = %d recipients, want 1", got)
	}
	if message := nextMessage(dataClient); string(message) != "data" {
		t.Errorf("data client received %q", message)
	}
	if message := nextMessage(ackClient); message != nil {
		t.Errorf("ack client must not receive a message, got %q", message)
	}

	if got := hub.Publish("ack/test-001", []byte("ack")); got != 1 {
		t.Fatalf("Publish ack = %d recipients, want 1", got)
	}
	if message := nextMessage(ackClient); string(message) != "ack" {
		t.Errorf("ack client received %q", message)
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
		t.Errorf("Publish data = %d recipients, want 2", got)
	}
	if got := hub.Publish("data/test-001", []byte("b")); got != 2 {
		t.Errorf("Publish data/test-001 = %d recipients, want 2", got)
	}
	if got := hub.Publish("error/test-001", []byte("c")); got != 1 {
		t.Errorf("Publish error/test-001 = %d recipients, want 1", got)
	}

	if message := nextMessage(exact); string(message) != "a" {
		t.Errorf("exact client received %q, want a", message)
	}
	if message := nextMessage(wildcard); string(message) != "b" {
		t.Errorf("wildcard client received %q, want b", message)
	}
	if message := nextMessage(all); string(message) != "a" {
		t.Errorf("all client received %q, want a", message)
	}
	if message := nextMessage(all); string(message) != "b" {
		t.Errorf("all client received %q, want b", message)
	}
	if message := nextMessage(all); string(message) != "c" {
		t.Errorf("all client received %q, want c", message)
	}
}

func TestHubBroadcastAll(t *testing.T) {
	hub := CreateHub()
	subscribed := newTestClient(hub)
	unsubscribed := newTestClient(hub)

	hub.Subscribe(subscribed, []string{"data/#"})

	if got := hub.BroadcastAll([]byte("critical")); got != 2 {
		t.Fatalf("BroadcastAll = %d recipients, want 2", got)
	}
	if message := nextMessage(subscribed); string(message) != "critical" {
		t.Errorf("subscribed client received %q", message)
	}
	if message := nextMessage(unsubscribed); string(message) != "critical" {
		t.Errorf("unsubscribed client received %q", message)
	}
}

func TestHubUnsubscribeAndRemove(t *testing.T) {
	hub := CreateHub()
	client := newTestClient(hub)

	hub.Subscribe(client, []string{"data/#", "ack/#"})
	hub.Unsubscribe(client, []string{"data/#"})

	labels := hub.Labels(client)
	if len(labels) != 1 || labels[0] != "ack/#" {
		t.Fatalf("Labels after unsubscribe = %v", labels)
	}
	if got := hub.Publish("data/test-001", []byte("data")); got != 0 {
		t.Errorf("client still receives data after unsubscribe: %d", got)
	}
	if got := hub.Publish("ack/test-001", []byte("ack")); got != 1 {
		t.Errorf("client did not receive ack: %d", got)
	}

	hub.RemoveClient(client)
	if got := hub.Publish("ack/test-001", []byte("ack")); got != 0 {
		t.Errorf("client still registered after RemoveClient: %d", got)
	}
}
