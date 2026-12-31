package diagnostics

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestResolverUsesBoundedDNSPortRatherThanHTTP(t *testing.T) {
	server, err := (&net.ListenConfig{}).ListenPacket(t.Context(), "udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); answerDNS(server) }()
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
		<-done
	})
	dialer := &net.Dialer{}
	n := Network{Admit: func(context.Context) error { return nil }, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "1.1.1.1:53" {
			t.Errorf("incorrect resolver destination %s", address)
		}
		return dialer.DialContext(ctx, network, server.LocalAddr().String())
	}}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if got := n.Probe(ctx, Target{Kind: "resolver", Host: "1.1.1.1"}); got != "reachable" {
		t.Fatalf("DNS probe: %s", got)
	}
}

func TestResolverCancellationDoesNotWaitForRetries(t *testing.T) {
	n := Network{Admit: func(context.Context) error { return nil }, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if n.Probe(ctx, Target{Kind: "resolver", Host: "8.8.8.8"}) != "resolver_failed" {
		t.Fatal("canceled resolver reported success")
	}
}

func answerDNS(server net.PacketConn) {
	for {
		buf := make([]byte, 512)
		count, peer, err := server.ReadFrom(buf)
		if err != nil {
			return
		}
		packet := dnsAnswer(buf[:count])
		if packet == nil {
			continue
		}
		if _, err := server.WriteTo(packet, peer); err != nil {
			return
		}
	}
}

func dnsAnswer(buf []byte) []byte {
	if len(buf) < 16 {
		return nil
	}
	end := 12
	for end < len(buf) && buf[end] != 0 {
		end += int(buf[end]) + 1
	}
	end++
	if end+4 > len(buf) {
		return nil
	}
	packet := append([]byte(nil), buf[:end+4]...)
	packet[2], packet[3] = 0x81, 0x80
	packet[10], packet[11] = 0, 0
	if packet[end] == 0 && packet[end+1] == 1 {
		packet[7] = 1
		packet = append(packet, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 30, 0, 4, 8, 8, 8, 8)
	}
	return packet
}
