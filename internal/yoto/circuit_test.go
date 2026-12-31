package yoto

import (
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
)

func TestCircuitStopsCallsAndAdmitsOnlyOneRecoveryProbe(t *testing.T) {
	p := fastPolicy()
	p.CircuitAfter = 2
	var calls atomic.Int32
	probe := make(chan struct{})
	release := make(chan struct{})
	c, clock := controlled(t, p, transportFunc(func(*http.Request) (*http.Response, error) {
		n := calls.Add(1)
		if n <= 2 {
			return answer(503, `unavailable`), nil
		}
		if n == 3 {
			close(probe)
			<-release
		}
		return answer(200, `{"devices":[]}`), nil
	}))
	a := managedAPI(t, c, "one")
	for i := 0; i < 2; i++ {
		_, _ = a.GetRaw(t.Context(), "private", "/unknown")
	}
	if _, err := a.Devices(t.Context(), "private"); !errors.Is(err, ErrCircuitOpen) {
		t.Fatal("open circuit did not reject")
	}
	if calls.Load() != 2 {
		t.Fatal("open circuit sent another request")
	}
	clock.advance(p.CircuitPause)
	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := a.Devices(t.Context(), "private"); err != nil {
			t.Error(err)
		}
	})
	<-probe
	if _, err := a.GetRaw(t.Context(), "private", "/unknown"); !errors.Is(err, ErrCircuitOpen) {
		t.Fatal("second recovery probe admitted")
	}
	close(release)
	wg.Wait()
	if _, err := a.Devices(t.Context(), "private"); err != nil {
		t.Fatal("successful probe did not recover")
	}
	if calls.Load() != 4 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestLateSuccessCannotCloseNewerCircuit(t *testing.T) {
	p := fastPolicy()
	p.CircuitAfter = 1
	c, _ := controlled(t, p, nil)
	_, _ = c.Client("one")
	old, err := c.admit(t.Context(), "one")
	if err != nil {
		t.Fatal(err)
	}
	failed, err := c.admit(t.Context(), "one")
	if err != nil {
		t.Fatal(err)
	}
	c.observe("one", failed, 0, true)
	c.observe("one", old, 0, false)
	if _, err := c.admit(t.Context(), "one"); !errors.Is(err, ErrCircuitOpen) {
		t.Fatal("late success closed the circuit")
	}
}
