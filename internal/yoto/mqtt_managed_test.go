package yoto

import (
	"context"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"kitandbard/internal/yoto/mqttfake"
)

func managedConfig(srv *httptest.Server) PlayerConnConfig {
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	return PlayerConnConfig{Broker: "wss://" + srv.Listener.Addr().String() + "/mqtt", Managed: true,
		DeviceID: "invented", ClientID: "KB_invented_test", RootCAs: roots,
		Topics: []Topic{TopicStatus, TopicEvents, TopicResponse}, Token: func() (string, error) { return "fake-jwt", nil }}
}

func TestManagedDialWaitsForSubscriptionsAndPreservesRetained(t *testing.T) {
	b := mqttfake.New(nil)
	srv := httptest.NewTLSServer(b)
	defer srv.Close()
	defer b.DropConnections()
	cfg := managedConfig(srv)
	got := make(chan bool, 2)
	cfg.OnPacket = func(_ Topic, _ []byte, retained bool) { got <- retained }
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	conn, err := DialPlayer(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if len(b.Subscriptions()) != 3 {
		t.Fatal("dial returned before SUBACKs")
	}
	b.PublishRetained("device/invented/data/status", []byte(`{"status":{}}`))
	b.Publish("device/invented/data/status", []byte(`{"status":{}}`))
	for _, want := range []bool{true, false} {
		select {
		case retained := <-got:
			if retained != want {
				t.Fatal("lost retained flag or reordered messages")
			}
		case <-ctx.Done():
			t.Fatal("missing packet")
		}
	}
}

func TestManagedDialRejectsRefusedSubscription(t *testing.T) {
	b := mqttfake.New(nil)
	b.SubscriptionCode = 0x80
	srv := httptest.NewTLSServer(b)
	defer srv.Close()
	defer b.DropConnections()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if conn, err := DialPlayer(ctx, managedConfig(srv)); err == nil {
		conn.Close()
		t.Fatal("accepted a refused subscription")
	}
}

func TestManagedDialCancellationClosesUnacknowledgedHandshake(t *testing.T) {
	accepted := make(chan struct{})
	closed := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{Subprotocols: []string{"mqtt"}}
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = ws.Close(); close(closed) }()
		close(accepted)
		for {
			if _, _, err := ws.ReadMessage(); err != nil {
				return // Deliberately never send a CONNACK.
			}
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() { _, err := DialPlayer(ctx, managedConfig(srv)); result <- err }()
	<-accepted
	cancel()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("canceled handshake succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not interrupt CONNACK wait")
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("canceled handshake leaked its socket")
	}
}
