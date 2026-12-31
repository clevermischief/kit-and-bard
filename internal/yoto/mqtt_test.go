package yoto

import (
	"context"
	"crypto/x509"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/yoto/mqttfake"
)

func TestPlayerConnAgainstFakeBroker(t *testing.T) {
	sent := make(chan string, 1)
	broker := mqttfake.New(func(topic string, payload []byte) { sent <- topic + " " + string(payload) })
	srv := httptest.NewTLSServer(broker)
	t.Cleanup(srv.Close)
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())

	got := make(chan string, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p, err := DialPlayer(ctx, PlayerConnConfig{
		Broker:    "wss://" + srv.Listener.Addr().String() + "/mqtt",
		DeviceID:  "dev-mini-1",
		ClientID:  "KBTEST-1",
		Topics:    []Topic{TopicEvents, TopicStatus},
		Token:     func() (string, error) { return "jwt", nil },
		RootCAs:   roots,
		OnMessage: func(topic Topic, payload []byte) { got <- string(topic) + " " + string(payload) },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	// DialPlayer subscribes from the connect handler without waiting for SUBACK.
	for len(broker.Subscriptions()) < 2 {
		select {
		case <-ctx.Done():
			t.Fatal("no subscriptions")
		case <-time.After(10 * time.Millisecond):
		}
	}
	if n := broker.Publish("device/dev-mini-1/data/status", []byte(`{"status":{}}`)); n != 1 {
		t.Fatalf("published to %d clients", n)
	}
	select {
	case m := <-got:
		if m != `data/status {"status":{}}` {
			t.Errorf("message = %q", m)
		}
	case <-ctx.Done():
		t.Fatal("no message")
	}

	if err := p.Send(ctx, EventsRequest()); err != nil {
		t.Fatal(err)
	}
	select {
	case m := <-sent:
		if !strings.HasPrefix(m, "device/dev-mini-1/command/events/request ") {
			t.Errorf("sent = %q", m)
		}
	case <-ctx.Done():
		t.Fatal("command not received")
	}
}
