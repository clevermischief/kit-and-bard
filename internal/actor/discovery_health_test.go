package actor

import (
	"errors"
	"testing"

	"kitandbard/internal/yoto"
)

func TestDiscoveryFailingNeedsTwoMissesInARow(t *testing.T) {
	_, opts := poolOptions()
	p, err := NewPool(opts)
	if err != nil {
		t.Fatal(err)
	}
	if p.DiscoveryFailing() {
		t.Fatal("failing before any discovery")
	}
	miss := discoveryResult{err: errors.New("upstream unavailable")}
	if n := p.applyDiscovery(t.Context(), miss); n != 1 || p.DiscoveryFailing() {
		t.Fatalf("one miss: %d in a row, failing %v; want 1, not failing", n, p.DiscoveryFailing())
	}
	if n := p.applyDiscovery(t.Context(), miss); n != 2 || !p.DiscoveryFailing() {
		t.Fatalf("two misses: %d in a row, failing %v; want 2, failing", n, p.DiscoveryFailing())
	}
	if n := p.applyDiscovery(t.Context(), discoveryResult{players: []Identity{}}); n != 0 || p.DiscoveryFailing() {
		t.Fatal("successful discovery still failing")
	}
	// A sign-in failure is its own cause, not a discovery warning sign.
	p.applyDiscovery(t.Context(), miss)
	p.applyDiscovery(t.Context(), discoveryResult{err: yoto.ErrSignInRequired})
	if p.DiscoveryFailing() {
		t.Fatal("sign-in reported as a discovery failure")
	}
}
