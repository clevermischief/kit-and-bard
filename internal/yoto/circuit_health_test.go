package yoto

import (
	"net/http"
	"sync/atomic"
	"testing"
)

func TestCircuitOpenReadsWithoutChangingTheCircuit(t *testing.T) {
	p := fastPolicy()
	p.CircuitAfter = 2
	var failing atomic.Bool
	failing.Store(true)
	var calls atomic.Int32
	c, clock := controlled(t, p, transportFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		if failing.Load() {
			return answer(503, `unavailable`), nil
		}
		return answer(200, `{"devices":[]}`), nil
	}))
	a := managedAPI(t, c, "one")
	if c.CircuitOpen("one") || c.CircuitOpen("unknown") {
		t.Fatal("closed circuit reported open")
	}
	for i := 0; i < 2; i++ {
		_, _ = a.GetRaw(t.Context(), "private", "/unknown")
	}
	before := calls.Load()
	for i := 0; i < 3; i++ {
		if !c.CircuitOpen("one") {
			t.Fatal("open circuit reported closed")
		}
	}
	clock.advance(p.CircuitPause)
	if !c.CircuitOpen("one") || calls.Load() != before {
		t.Fatal("reading the circuit healed it or sent a request")
	}
	failing.Store(false)
	if _, err := a.Devices(t.Context(), "private"); err != nil {
		t.Fatal(err)
	}
	if c.CircuitOpen("one") {
		t.Fatal("a success did not close the circuit")
	}
}
