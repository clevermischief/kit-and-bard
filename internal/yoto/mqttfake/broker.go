// Package mqttfake is a minimal MQTT 3.1.1 broker over WebSocket, for offline tests and the
// per-connection memory experiment. It speaks just
// enough of the protocol for yoto.PlayerConn: CONNECT, SUBSCRIBE, UNSUBSCRIBE, PUBLISH
// (QoS 0 and 1), PINGREQ and DISCONNECT. It accepts any credentials, matches topic filters
// exactly (no wildcards) and grants QoS 0 to every subscription.
package mqttfake

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// MQTT control packet types (high nibble of the fixed header).
const (
	pktConnect     = 1
	pktPublish     = 3
	pktSubscribe   = 8
	pktUnsubscribe = 10
	pktPingreq     = 12
	pktDisconnect  = 14

	maxPacket    = 1 << 20
	writeTimeout = 10 * time.Second
)

var errMalformed = errors.New("mqttfake: malformed packet")

// Broker serves MQTT over WebSocket on any path. Its zero value is not usable; call New.
type Broker struct {
	// SubscriptionCode is immutable after serving starts; 0x80 simulates refusal.
	SubscriptionCode byte
	upgrader         websocket.Upgrader
	onPublish        func(topic string, payload []byte)

	mu      sync.Mutex
	clients map[*client]struct{}
}

// New returns a broker. onPublish, if not nil, sees every PUBLISH a client sends; it runs on
// that client's read goroutine and must not block.
func New(onPublish func(topic string, payload []byte)) *Broker {
	return &Broker{
		upgrader:  websocket.Upgrader{Subprotocols: []string{"mqtt"}},
		onPublish: onPublish,
		clients:   map[*client]struct{}{},
	}
}

type client struct {
	ws  *websocket.Conn
	wmu sync.Mutex // one writer at a time on ws

	mu   sync.Mutex
	subs map[string]struct{}
}

// ServeHTTP upgrades the request and serves one MQTT client until it disconnects.
func (b *Broker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ws, err := b.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // Upgrade has already answered
	}
	c := &client{ws: ws, subs: map[string]struct{}{}}
	b.mu.Lock()
	b.clients[c] = struct{}{}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.clients, c)
		b.mu.Unlock()
		_ = ws.Close()
	}()
	br := bufio.NewReader(&wsReader{ws: ws})
	for {
		hdr, body, err := readPacket(br)
		if err != nil {
			return
		}
		if !b.handle(c, hdr, body) {
			return
		}
	}
}

// handle answers one packet; false ends the connection.
func (b *Broker) handle(c *client, hdr byte, body []byte) bool {
	switch hdr >> 4 {
	case pktConnect:
		return c.write([]byte{0x20, 0x02, 0x00, 0x00}) == nil
	case pktSubscribe:
		return b.subscribe(c, body)
	case pktUnsubscribe:
		return b.unsubscribe(c, body)
	case pktPublish:
		return b.publishIn(c, hdr, body)
	case pktPingreq:
		return c.write([]byte{0xD0, 0x00}) == nil
	case pktDisconnect:
		return false
	default: // PUBACK and the rest need no answer at QoS 0
		return true
	}
}

func (b *Broker) subscribe(c *client, body []byte) bool {
	if len(body) < 2 {
		return false
	}
	rest := body[2:]
	var granted []byte
	for len(rest) > 0 {
		topic, r, ok := readString(rest)
		if !ok || len(r) < 1 {
			return false
		}
		c.mu.Lock()
		c.subs[topic] = struct{}{}
		c.mu.Unlock()
		granted = append(granted, b.SubscriptionCode)
		rest = r[1:]
	}
	ack := append([]byte{0x90}, remainingLength(2+len(granted))...)
	ack = append(ack, body[0], body[1])
	return c.write(append(ack, granted...)) == nil
}

func (b *Broker) unsubscribe(c *client, body []byte) bool {
	if len(body) < 2 {
		return false
	}
	for rest := body[2:]; len(rest) > 0; {
		topic, r, ok := readString(rest)
		if !ok {
			return false
		}
		c.mu.Lock()
		delete(c.subs, topic)
		c.mu.Unlock()
		rest = r
	}
	return c.write([]byte{0xB0, 0x02, body[0], body[1]}) == nil
}

func (b *Broker) publishIn(c *client, hdr byte, body []byte) bool {
	topic, rest, ok := readString(body)
	if !ok {
		return false
	}
	qos := (hdr >> 1) & 0x03
	if qos > 0 {
		if len(rest) < 2 {
			return false
		}
		if c.write([]byte{0x40, 0x02, rest[0], rest[1]}) != nil {
			return false
		}
		rest = rest[2:]
	}
	if b.onPublish != nil {
		b.onPublish(topic, rest)
	}
	return true
}

// Publish sends payload at QoS 0 to every client subscribed to topic and returns how many
// clients it reached.
func (b *Broker) Publish(topic string, payload []byte) int {
	return b.publish(topic, payload, false)
}

// PublishRetained exercises retained-state rejection in runtime tests.
func (b *Broker) PublishRetained(topic string, payload []byte) int {
	return b.publish(topic, payload, true)
}

func (b *Broker) publish(topic string, payload []byte, retained bool) int {
	header := byte(0x30)
	if retained {
		header |= 1
	}
	pkt := append([]byte{header}, remainingLength(2+len(topic)+len(payload))...)
	pkt = binary.BigEndian.AppendUint16(pkt, uint16(len(topic)))
	pkt = append(pkt, topic...)
	pkt = append(pkt, payload...)
	n := 0
	for _, c := range b.snapshot() {
		if c.subscribed(topic) && c.write(pkt) == nil {
			n++
		}
	}
	return n
}

// DropConnections simulates an unexpected outage, without stopping the listener.
func (b *Broker) DropConnections() {
	for _, c := range b.snapshot() {
		_ = c.ws.Close()
	}
}

// Subscriptions returns every topic filter some client is subscribed to, once per client.
func (b *Broker) Subscriptions() []string {
	var out []string
	for _, c := range b.snapshot() {
		c.mu.Lock()
		for t := range c.subs {
			out = append(out, t)
		}
		c.mu.Unlock()
	}
	return out
}

// Clients returns the number of connected clients.
func (b *Broker) Clients() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.clients)
}

func (b *Broker) snapshot() []*client {
	b.mu.Lock()
	defer b.mu.Unlock()
	cs := make([]*client, 0, len(b.clients))
	for c := range b.clients {
		cs = append(cs, c)
	}
	return cs
}

func (c *client) subscribed(topic string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.subs[topic]
	return ok
}

func (c *client) write(pkt []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if err := c.ws.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return err
	}
	return c.ws.WriteMessage(websocket.BinaryMessage, pkt)
}

// wsReader turns WebSocket messages into one byte stream: MQTT packets may span messages.
type wsReader struct {
	ws *websocket.Conn
	r  io.Reader
}

func (w *wsReader) Read(p []byte) (int, error) {
	for {
		if w.r == nil {
			_, r, err := w.ws.NextReader()
			if err != nil {
				return 0, err
			}
			w.r = r
		}
		n, err := w.r.Read(p)
		if errors.Is(err, io.EOF) {
			w.r = nil
			if n == 0 {
				continue
			}
			err = nil
		}
		return n, err
	}
}

func readPacket(r *bufio.Reader) (byte, []byte, error) {
	hdr, err := r.ReadByte()
	if err != nil {
		return 0, nil, err
	}
	n, mult := 0, 1
	for i := 0; ; i++ {
		if i == 4 {
			return 0, nil, errMalformed
		}
		b, err := r.ReadByte()
		if err != nil {
			return 0, nil, err
		}
		n += int(b&0x7F) * mult
		if b&0x80 == 0 {
			break
		}
		mult *= 128
	}
	if n > maxPacket {
		return 0, nil, errMalformed
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	return hdr, body, nil
}

func readString(b []byte) (string, []byte, bool) {
	if len(b) < 2 {
		return "", nil, false
	}
	n := int(binary.BigEndian.Uint16(b))
	if len(b) < 2+n {
		return "", nil, false
	}
	return string(b[2 : 2+n]), b[2+n:], true
}

func remainingLength(n int) []byte {
	var out []byte
	for {
		d := byte(n % 128)
		n /= 128
		if n > 0 {
			d |= 0x80
		}
		out = append(out, d)
		if n == 0 {
			return out
		}
	}
}
