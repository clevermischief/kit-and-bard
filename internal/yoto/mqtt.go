package yoto

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// MQTT connection constants.
const (
	// BrokerURL is the one broker Yoto documents for all accounts.
	BrokerURL = "wss://aqrphjqbp3u2z-ats.iot.eu-west-2.amazonaws.com:443/mqtt"

	// KeepAlive is the MQTT keep-alive Yoto's docs use.
	KeepAlive = 300 * time.Second

	// ActivityEvery is how often a client publishes events/request so Yoto does not close the
	// connection as idle after about 5 minutes. PINGREQ alone is not relied on.
	ActivityEvery = 295 * time.Second

	authorizerSuffix = "?x-amz-customauthorizer-name=PublicJWTAuthorizer"
	connectTimeout   = 20 * time.Second
)

// ErrNotConnected is returned by Send while the connection is down.
var ErrNotConnected = errors.New("yoto mqtt: not connected")

// PlayerConnConfig configures one player's MQTT connection. The broker checks the JWT only
// at connect, so Token is called again on every reconnect.
type PlayerConnConfig struct {
	Broker   string // BrokerURL in production
	DeviceID string
	// ClientID must be unique per connection: AWS IoT drops the older session when a second
	// one connects with the same ID.
	ClientID string
	// Topics are the suffixes after "device/{id}/" to subscribe to.
	Topics []Topic
	Token  func() (string, error)
	// RootCAs is nil in production (system roots); tests and the memory experiment pass the
	// fake broker's certificate.
	RootCAs *x509.CertPool
	// OnMessage runs on the client's delivery goroutine, in arrival order; it must not block.
	OnMessage func(topic Topic, payload []byte)
	OnConnect func()
	OnLost    func(error)
	// Managed disables library reconnects; the actor owns backoff and tokens.
	Managed bool
	// OnPacket preserves the broker's retained flag for runtime projections.
	OnPacket func(topic Topic, payload []byte, retained bool)
}

// PlayerConn is one WSS MQTT connection to one player's topics. Managed sessions
// leave reconnect ownership to the actor; discovery sessions reconnect internally.
type PlayerConn struct {
	client   mqtt.Client
	deviceID string
}

// DialPlayer connects and subscribes. Managed sessions wait for SUBACKs and
// disable automatic reconnect. Discovery sessions retain their existing loop.
func DialPlayer(ctx context.Context, cfg PlayerConnConfig) (*PlayerConn, error) {
	opts := playerOptions(cfg)
	var c mqtt.Client
	if cfg.Managed {
		var err error
		c, err = managedClient(ctx, opts)
		if err != nil {
			return nil, err
		}
	} else {
		c = mqtt.NewClient(opts)
		if err := waitToken(ctx, c.Connect()); err != nil {
			c.Disconnect(0)
			return nil, errors.New("mqtt connection failed")
		}
	}
	if cfg.Managed {
		if err := subscribePlayer(ctx, c, cfg); err != nil {
			c.Disconnect(250)
			return nil, err
		}
	}
	return &PlayerConn{client: c, deviceID: cfg.DeviceID}, nil
}

func subscribePlayer(ctx context.Context, c mqtt.Client, cfg PlayerConnConfig) error {
	prefix := "device/" + cfg.DeviceID + "/"
	for _, topic := range cfg.Topics {
		token := c.Subscribe(prefix+string(topic), 1, playerDelivery(cfg))
		if err := waitToken(ctx, token); err != nil {
			return ErrMQTTSubscribe
		}
		// Paho does not turn a SUBACK failure code into Token.Error().
		result, ok := token.(*mqtt.SubscribeToken)
		if !ok || result.Result()[prefix+string(topic)] > 1 {
			return ErrMQTTSubscribe
		}
	}
	return nil
}

func playerDelivery(cfg PlayerConnConfig) mqtt.MessageHandler {
	prefix := "device/" + cfg.DeviceID + "/"
	return func(_ mqtt.Client, m mqtt.Message) {
		topic := Topic(strings.TrimPrefix(m.Topic(), prefix))
		if cfg.OnPacket != nil {
			cfg.OnPacket(topic, m.Payload(), m.Retained())
		} else if cfg.OnMessage != nil {
			cfg.OnMessage(topic, m.Payload())
		}
	}
}

func playerOptions(cfg PlayerConnConfig) *mqtt.ClientOptions {
	prefix := "device/" + cfg.DeviceID + "/"
	opts := mqtt.NewClientOptions().
		AddBroker(cfg.Broker).
		SetClientID(cfg.ClientID).
		SetProtocolVersion(4). // MQTT 3.1.1
		SetCleanSession(true).
		SetKeepAlive(KeepAlive).
		SetConnectTimeout(connectTimeout).
		SetWriteTimeout(5 * time.Second).
		SetTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12, RootCAs: cfg.RootCAs}).
		SetAutoReconnect(!cfg.Managed).
		SetMaxReconnectInterval(2 * time.Minute).
		SetCredentialsProvider(func() (string, string) {
			tok, err := cfg.Token()
			if err != nil {
				return "", "" // the broker refuses the connect; the next retry asks again
			}
			return cfg.DeviceID + authorizerSuffix, tok
		})
	deliver := playerDelivery(cfg)
	opts.SetOnConnectHandler(func(c mqtt.Client) {
		if cfg.Managed {
			return // Managed subscriptions below wait for every SUBACK.
		}
		for _, t := range cfg.Topics {
			c.Subscribe(prefix+string(t), 1, deliver)
		}
		if cfg.OnConnect != nil {
			cfg.OnConnect()
		}
	})
	opts.SetConnectionLostHandler(func(_ mqtt.Client, err error) {
		if cfg.OnLost != nil {
			cfg.OnLost(err)
		}
	})

	return opts
}

// Send publishes a command to the player.
func (p *PlayerConn) Send(ctx context.Context, cmd Command) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !p.client.IsConnectionOpen() {
		return ErrNotConnected
	}
	payload, err := cmd.Payload()
	if err != nil {
		return err
	}
	if err := waitToken(ctx, p.client.Publish(cmd.Topic(p.deviceID), 0, false, payload)); err != nil {
		return fmt.Errorf("mqtt send %s: %w", cmd.Name, err)
	}
	return nil
}

// Close sends DISCONNECT and stops reconnecting.
func (p *PlayerConn) Close() { p.client.Disconnect(250) }

func waitToken(ctx context.Context, t mqtt.Token) error {
	select {
	case <-t.Done():
		return t.Error()
	case <-ctx.Done():
		return ctx.Err()
	}
}
