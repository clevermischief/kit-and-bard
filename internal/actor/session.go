package actor

import (
	"context"
	"errors"
	"time"

	"kitandbard/internal/yoto"
)

type receipt struct {
	packet Packet
	at     time.Time
}

// BackoffCap is pure and saturates before shifting to prevent overflow.
func BackoffCap(attempt int) time.Duration {
	return min(5*time.Minute, time.Second*time.Duration(1<<min(max(attempt, 0), 9)))
}

func (p *Pool) runPlayer(ctx context.Context, identity Identity, delay time.Duration) {
	state := New(identity)
	if p.opts.Wait(ctx, delay) != nil {
		return
	}
	for attempt := 0; ctx.Err() == nil; attempt++ {
		started, next, err := p.session(ctx, identity, state)
		if err != nil && ctx.Err() == nil {
			p.opts.Logger.WarnContext(ctx, "player connection interrupted", "stage", yoto.MQTTFailureStage(err), "model", identity.Model, "attempt", attempt)
		}
		state = Disconnected(next)
		p.update(Project(state, p.opts.Now()))
		if errors.Is(err, yoto.ErrSignInRequired) {
			select {
			case p.failed <- struct{}{}:
			default:
			}
			return
		}
		if !started.IsZero() && p.opts.Now().Sub(started) >= time.Minute {
			attempt = 0
		}
		if p.opts.Wait(ctx, p.opts.Jitter(BackoffCap(attempt))) != nil {
			return
		}
	}
}

func (p *Pool) session(ctx context.Context, identity Identity, state State) (time.Time, State, error) {
	messages := make(chan receipt, 64)
	lost := make(chan struct{}, 1)
	fail := func() {
		select {
		case lost <- struct{}{}:
		default:
		}
	}
	delivery := Delivery{Lost: fail, Packet: func(topic yoto.Topic, body []byte, retained bool) {
		packet, err := Decode(topic, body)
		if err != nil || retained {
			return
		}
		select {
		case messages <- receipt{packet, p.opts.Now()}:
		default:
			fail()
		}
	}}
	conn, err := p.dial(ctx, identity, delivery)
	if err != nil {
		return time.Time{}, state, err
	}
	defer conn.Close()
	state.session = true
	controls := p.openControls(identity.ID)
	defer p.closeControls(identity.ID, controls)
	news := p.openStreamNews(identity.ID)
	defer p.closeStreamNews(identity.ID, news)
	started := p.opts.Now()
	state, err = p.connected(ctx, conn, sessionInput{messages, lost, controls, news}, state)
	return started, state, err
}

func (p *Pool) dial(ctx context.Context, identity Identity, delivery Delivery) (Connection, error) {
	select {
	case p.dials <- struct{}{}:
		defer func() { <-p.dials }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	bounded, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	return p.opts.Dial(bounded, identity, delivery)
}

type sessionInput struct {
	messages <-chan receipt
	lost     <-chan struct{}
	controls *controlMailbox
	news     <-chan serviceHeard
}

func (p *Pool) connected(ctx context.Context, conn Connection, input sessionInput, state State) (State, error) {
	activity := time.NewTicker(yoto.ActivityEvery)
	status := time.NewTicker(5 * time.Minute)
	expiry := time.NewTicker(time.Second)
	defer activity.Stop()
	defer status.Stop()
	defer expiry.Stop()
	if err := requestState(ctx, conn, true); err != nil {
		return state, err
	}
	asks := asker{conn: conn}
	_, arrivals := p.watching()
	watched := newWatchAsks(arrivals, p.opts.Now())
	quiet := quietWatch{logger: p.opts.Logger}
	show := func(state State) error { return p.show(ctx, conn, &quiet, state, input.controls.nonce) }
	for {
		var err error
		select {
		case <-ctx.Done():
			return state, ctx.Err()
		case <-input.lost:
			return state, yoto.ErrNotConnected
		case message := <-input.messages:
			before := state
			quiet.heard(before, message)
			state = Apply(state, message.packet, message.at)
			if err = show(state); err == nil {
				err = asks.after(ctx, before, state, message)
			}
		case ticket := <-input.controls.requests:
			var lost bool
			state, lost = p.handleControl(ctx, conn, input, state, ticket)
			err = show(state)
			if lost {
				return state, ErrControlUncertain
			}
		case heard := <-input.news:
			state = applyServiceHeard(state, heard)
			err = show(state)
		case <-expiry.C:
			quiet.tick(state, p.opts.Now())
			if err = show(state); err == nil {
				err = p.askWatched(ctx, conn, &watched, state)
			}
		case <-activity.C:
			err = requestState(ctx, conn, false)
		case <-status.C:
			err = sendBounded(ctx, conn, yoto.StatusRequest())
		}
		if err != nil {
			return state, err
		}
	}
}

// show publishes the player as it stands and, when a play it was reporting has just turned
// unknown, asks it at once for its whole state.
func (p *Pool) show(ctx context.Context, conn Connection, quiet *quietWatch, state State, nonce string) error {
	now := p.opts.Now()
	view := controlProjection(state, now, nonce)
	p.update(view)
	return quiet.check(ctx, conn, state, view, now)
}

// StatusAfterChange spaces the status requests that follow card or playback events.
const StatusAfterChange = 10 * time.Second

// after asks the player for what its report could not say. Status (the slot,
// card presence, playback) only arrives on request, so a card or playback change
// in events is followed by one, at most every StatusAfterChange. A player heard
// after a silence (asleep, then woken) may send only part of its state, so it is
// asked for both, as on connecting.
type asker struct {
	conn        Connection
	statusAsked time.Time
}

func (a *asker) after(ctx context.Context, before, after State, message receipt) error {
	// A new session already asked for both when it connected.
	if !before.disconnected && !before.lastPacket.IsZero() && after.lastPacket.Sub(before.lastPacket) >= FreshFor {
		a.statusAsked = message.at
		return requestState(ctx, a.conn, true)
	}
	if message.packet.kind != yoto.TopicEvents || message.at.Sub(a.statusAsked) < StatusAfterChange {
		return nil
	}
	if before.card.value == after.card.value && before.playback.value == after.playback.value && !presenceMissing(after, message.at) {
		return nil
	}
	a.statusAsked = message.at
	return sendBounded(ctx, a.conn, yoto.StatusRequest())
}

func requestState(ctx context.Context, conn Connection, initial bool) error {
	if err := sendBounded(ctx, conn, yoto.EventsRequest()); err != nil {
		return err
	}
	if initial {
		return sendBounded(ctx, conn, yoto.StatusRequest())
	}
	return nil
}

func sendBounded(ctx context.Context, conn Connection, command yoto.Command) error {
	bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return conn.Send(bounded, command)
}

// presenceMissing reports a card in the events with no current word on where it came from
// (slot or remote): after a reconnect or a lapse, only a status reply says, and until one
// arrives the card is not controllable.
func presenceMissing(s State, now time.Time) bool {
	return fresh(s.card, now) && s.card.value != "" && !fresh(s.presence, now)
}
