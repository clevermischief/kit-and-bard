package yoto

import (
	"errors"
	"testing"

	mqtt "github.com/eclipse/paho.mqtt.golang/packets"
)

func TestMQTTErrorsExposeOnlyFixedLabels(t *testing.T) {
	for _, test := range []struct {
		err   error
		stage string
	}{
		{mqtt.ErrorRefusedIDRejected, "mqtt_identifier"},
		{mqtt.ErrorRefusedNotAuthorised, "mqtt_authentication"},
		{errors.New("private credentials must never appear"), "mqtt_connect"},
	} {
		err := mqttHandshakeError(test.err)
		if !errors.Is(err, ErrNotConnected) || MQTTFailureStage(err) != test.stage {
			t.Fatal("incorrect safe error classification")
		}
		if err.Error() == test.err.Error() {
			t.Fatal("upstream error was exposed")
		}
	}
}
