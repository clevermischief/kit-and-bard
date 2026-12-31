package yoto

import (
	"errors"

	mqtt "github.com/eclipse/paho.mqtt.golang/packets"
)

var (
	ErrMQTTWebSocket      = errors.New("mqtt websocket handshake unavailable")
	ErrMQTTHandshake      = errors.New("mqtt connect handshake unavailable")
	ErrMQTTSubscribe      = errors.New("mqtt subscription unavailable")
	ErrMQTTAuthentication = errors.New("mqtt authentication refused")
	ErrMQTTIdentifier     = errors.New("mqtt client identifier refused")
)

// MQTTFailureStage is a fixed safe label, never an upstream error, URL or body.
func MQTTFailureStage(err error) string {
	switch {
	case errors.Is(err, ErrMQTTAuthentication):
		return "mqtt_authentication"
	case errors.Is(err, ErrMQTTIdentifier):
		return "mqtt_identifier"
	case errors.Is(err, ErrMQTTWebSocket):
		return "websocket"
	case errors.Is(err, ErrMQTTHandshake):
		return "mqtt_connect"
	case errors.Is(err, ErrMQTTSubscribe):
		return "subscribe"
	default:
		return "session"
	}
}

func mqttHandshakeError(err error) error {
	if errors.Is(err, mqtt.ErrorRefusedNotAuthorised) || errors.Is(err, mqtt.ErrorRefusedBadUsernameOrPassword) {
		return errors.Join(ErrNotConnected, ErrMQTTAuthentication)
	}
	if errors.Is(err, mqtt.ErrorRefusedIDRejected) {
		return errors.Join(ErrNotConnected, ErrMQTTIdentifier)
	}
	return errors.Join(ErrNotConnected, ErrMQTTHandshake)
}
