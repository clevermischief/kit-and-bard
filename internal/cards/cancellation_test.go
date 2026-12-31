package cards

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
)

func TestHiddenPlayerCancelsLookupAndCannotBeRestoredByLateSuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := resolverOptions()
		started := make(chan struct{})
		opts.Fetch = func(ctx context.Context, _ string) (yoto.CardTitleInfo, error) {
			close(started)
			<-ctx.Done()
			return yoto.CardTitleInfo{Title: "Private hidden title", UpdatedAt: "v1"}, nil
		}
		r, stop := runResolver(t, opts)
		defer stop()
		r.Update("ready", []actor.Snapshot{cardPlayer("CardA", "v1")}, false)
		<-started
		r.Update("ready", nil, true)
		synctest.Wait()
		fleet := f.current()
		if len(fleet.Players) != 0 || len(fleet.Titles) != 0 || !fleet.Replace || f.repo.writes != 0 {
			t.Fatal("late metadata response reintroduced hidden-player data")
		}
	})
}

func TestCardTransitionCancelsOldLookupAndPublishesCurrentFleet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := resolverOptions()
		started := make(chan struct{})
		opts.Fetch = func(ctx context.Context, id string) (yoto.CardTitleInfo, error) {
			if id == "CardA" {
				close(started)
				<-ctx.Done()
				return yoto.CardTitleInfo{Title: "Old card"}, nil
			}
			return yoto.CardTitleInfo{Title: "New card", UpdatedAt: "v2"}, nil
		}
		r, stop := runResolver(t, opts)
		defer stop()
		r.Update("ready", []actor.Snapshot{cardPlayer("CardA", "v1")}, false)
		<-started
		r.Update("ready", []actor.Snapshot{cardPlayer("CardB", "v2")}, false)
		synctest.Wait()
		fleet := f.current()
		if len(fleet.Titles) != 1 || fleet.Titles["CardB"] != "New card" || fleet.Players[0].CardID != "CardB" {
			t.Fatal("late lookup overwrote the current card")
		}
	})
}

func TestScopeFailurePausesFleetLookupsUntilAccountVersionChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := resolverOptions()
		opts.Fetch = func(context.Context, string) (yoto.CardTitleInfo, error) {
			f.calls.Add(1)
			return yoto.CardTitleInfo{}, yoto.ErrScopeMissing
		}
		r, stop := runResolver(t, opts)
		defer stop()
		fleet := []actor.Snapshot{cardPlayer("CardA", "v1"), cardPlayer("CardB", "v1")}
		r.Update("ready", fleet, false)
		synctest.Wait()
		time.Sleep(time.Minute)
		synctest.Wait()
		if f.calls.Load() != 1 {
			t.Fatal("denied scope caused repeated per-card requests")
		}
		f.account.Add(1)
		r.Update("ready", fleet, true)
		synctest.Wait()
		if f.calls.Load() != 2 {
			t.Fatal("new sign-in did not clear metadata pause")
		}
	})
}

func TestWorkerCancellationInterruptsProvider(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, opts := resolverOptions()
		started, ended := make(chan struct{}), make(chan struct{})
		opts.Fetch = func(ctx context.Context, _ string) (yoto.CardTitleInfo, error) {
			close(started)
			<-ctx.Done()
			close(ended)
			return yoto.CardTitleInfo{}, ctx.Err()
		}
		r, stop := runResolver(t, opts)
		r.Update("ready", []actor.Snapshot{cardPlayer("CardA", "v1")}, false)
		<-started
		stop()
		select {
		case <-ended:
		default:
			t.Fatal("shutdown leaked provider work")
		}
	})
}

func TestLookupDeadlineUsesNegativeCooldown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := resolverOptions()
		opts.Fetch = func(ctx context.Context, _ string) (yoto.CardTitleInfo, error) {
			f.calls.Add(1)
			<-ctx.Done()
			return yoto.CardTitleInfo{}, ctx.Err()
		}
		r, stop := runResolver(t, opts)
		defer stop()
		r.Update("ready", []actor.Snapshot{cardPlayer("CardA", "v1")}, false)
		time.Sleep(46 * time.Second)
		synctest.Wait()
		if f.calls.Load() != 1 {
			t.Fatal("expired lookup was immediately retried")
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if f.calls.Load() != 1 {
			t.Fatal("lookup deadline did not retain cooldown")
		}
	})
}
