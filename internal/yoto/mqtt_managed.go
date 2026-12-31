package yoto

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/gorilla/websocket"
)

// managedClient bounds TCP/TLS/WebSocket and MQTT handshakes with the actor's
// context. Cancellation closes even a connection waiting for a broker CONNACK.
func managedClient(ctx context.Context, opts *mqtt.ClientOptions) (mqtt.Client, error) {
	var mu sync.Mutex
	var socket net.Conn
	var openFailed bool
	stop := context.AfterFunc(ctx, func() {
		mu.Lock()
		defer mu.Unlock()
		if socket != nil {
			_ = socket.Close()
		}
	})
	defer stop()
	opts.SetCustomOpenConnectionFn(func(uri *url.URL, options mqtt.ClientOptions) (net.Conn, error) {
		dialer := websocket.Dialer{Proxy: http.ProxyFromEnvironment, HandshakeTimeout: connectTimeout,
			TLSClientConfig: options.TLSConfig, Subprotocols: []string{"mqtt"}}
		ws, response, err := dialer.DialContext(ctx, uri.String(), nil)
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if err != nil {
			mu.Lock()
			openFailed = true
			mu.Unlock()
			return nil, ErrNotConnected
		}
		ws.SetReadLimit(128 * 1024)
		mu.Lock()
		defer mu.Unlock()
		if ctx.Err() != nil {
			_ = ws.Close()
			return nil, ctx.Err()
		}
		socket = &mqttSocket{Conn: ws}
		return socket, nil
	})
	c := mqtt.NewClient(opts)
	token := c.Connect()
	err := waitToken(ctx, token)
	if err != nil {
		// DialContext and socket closure make completion cancellation-aware.
		<-token.Done()
		c.Disconnect(250)
		mu.Lock()
		defer mu.Unlock()
		if openFailed {
			return nil, errors.Join(ErrNotConnected, ErrMQTTWebSocket)
		}
		return nil, mqttHandshakeError(err)
	}
	return c, nil
}

type mqttSocket struct {
	*websocket.Conn
	reader io.Reader
	write  sync.Mutex
}

func (s *mqttSocket) Read(body []byte) (int, error) {
	for {
		if s.reader == nil {
			_, reader, err := s.NextReader()
			if err != nil {
				return 0, err
			}
			s.reader = reader
		}
		n, err := s.reader.Read(body)
		if err == io.EOF {
			s.reader = nil
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}

func (s *mqttSocket) Write(body []byte) (int, error) {
	s.write.Lock()
	defer s.write.Unlock()
	if err := s.WriteMessage(websocket.BinaryMessage, body); err != nil {
		return 0, err
	}
	return len(body), nil
}

func (s *mqttSocket) SetDeadline(at time.Time) error {
	if err := s.SetReadDeadline(at); err != nil {
		return err
	}
	return s.SetWriteDeadline(at)
}
