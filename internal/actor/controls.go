package actor

import (
	"context"
	"strconv"
	"sync/atomic"
	"time"

	"kitandbard/internal/yoto"
)

type controlTicket struct {
	ctx     context.Context
	request ControlRequest
	result  chan error
}

type controlMailbox struct {
	requests    chan controlTicket
	done        chan struct{}
	nonce       string
	account     uint64
	busy        atomic.Bool
	used        string
	lastRefresh time.Time
	playSerial  uint64
	// The last volume target sent and the volume reading it was based on, so
	// taps sent before the player reports add up instead of repeating one step.
	volumeTarget *int64
	volumeBase   int64
}

// Command admits one user operation into an existing session, never a future
// reconnect. It neither retries a mutation nor optimistically changes state.
func (p *Pool) Command(ctx context.Context, id string, request ControlRequest) error {
	if !ValidControlRequest(request) {
		return ErrControlInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	mailbox := p.controls[id]
	ready := p.status == "ready"
	p.mu.Unlock()
	if mailbox == nil || !ready {
		return ErrControlUnavailable
	}
	if !mailbox.busy.CompareAndSwap(false, true) {
		return ErrControlBusy
	}
	defer mailbox.busy.Store(false)
	ticket := controlTicket{ctx, request, make(chan error, 1)}
	select {
	case mailbox.requests <- ticket:
	case <-mailbox.done:
		return ErrControlUnavailable
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-ticket.result:
		return err
	case <-mailbox.done:
		return ErrControlUncertain
	case <-ctx.Done():
		return ErrControlUncertain
	}
}

func (p *Pool) openControls(id string) *controlMailbox {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.controlSerial++
	mailbox := &controlMailbox{requests: make(chan controlTicket, 1), done: make(chan struct{}), account: p.accountVersion()}
	if p.opts.CommandEpoch != "" {
		mailbox.nonce = p.opts.CommandEpoch + ":" + strconv.FormatUint(p.controlSerial, 10)
		p.controls[id] = mailbox
	}
	return mailbox
}

func (p *Pool) closeControls(id string, mailbox *controlMailbox) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.controls[id] == mailbox {
		delete(p.controls, id)
	}
	close(mailbox.done)
}

func (p *Pool) handleControl(ctx context.Context, conn Connection, input sessionInput, state State, ticket controlTicket) (State, bool) {
	if ctx.Err() != nil {
		ticket.result <- ErrControlUnavailable
		return state, true
	}
	if err := ticket.ctx.Err(); err != nil {
		ticket.result <- err
		return state, false
	}
	operation, cancel := context.WithCancel(ticket.ctx)
	stop := context.AfterFunc(ctx, cancel)
	defer func() { stop(); cancel() }()
	if err := p.authorizeControl(operation, state.identity.ID, input.controls); err != nil {
		ticket.result <- err
		return state, false
	}
	state, lost := drainControlInput(state, input)
	if lost {
		ticket.result <- ErrControlUnavailable
		return state, true
	}
	if err := operation.Err(); err != nil {
		ticket.result <- err
		return state, false
	}
	view := controlProjection(state, p.opts.Now(), input.controls.nonce)
	command, err := p.prepareControl(view, input.controls, ticket.request)
	if err != nil {
		ticket.result <- err
		return state, false
	}
	if consumesRevision(ticket.request.Action) {
		input.controls.used = view.ControlRevision
	}
	started := p.opts.Now()
	if err := sendBounded(operation, conn, command); err != nil {
		ticket.result <- ErrControlUncertain
		return state, true // Abandon this session; never replay a command on reconnect.
	}
	state = p.recordPlaySend(state, input.controls, ticket.request, started)
	ticket.result <- nil // Broker handoff only; never a claim of player completion.
	if requestAfterControl(ctx, conn, ticket.request.Action) != nil {
		return state, true
	}
	return state, false
}

func (p *Pool) authorizeControl(ctx context.Context, id string, mailbox *controlMailbox) error {
	status, err := p.opts.Account(ctx)
	if err != nil || (status != "ok" && status != "refreshing") || p.accountVersion() != mailbox.account {
		return ErrControlUnavailable
	}
	if p.opts.AllowControl == nil || !p.opts.AllowControl(id) {
		return ErrControlUnavailable
	}
	return nil
}

func requestAfterControl(ctx context.Context, conn Connection, action string) error {
	command := yoto.EventsRequest()
	if action == "volume_up" || action == "volume_down" || action == ActionVolumeSet {
		command = yoto.StatusRequest()
	}
	return sendBounded(ctx, conn, command)
}

func (p *Pool) prepareControl(view Snapshot, mailbox *controlMailbox, request ControlRequest) (yoto.Command, error) {
	if request.Start != nil && (p.opts.AllowStart == nil || !p.opts.AllowStart(*request.Start)) {
		return yoto.Command{}, ErrControlChanged
	}
	if request.Action == "refresh" {
		now := p.opts.Now()
		if !mailbox.lastRefresh.IsZero() && now.Sub(mailbox.lastRefresh) < 5*time.Second {
			return yoto.Command{}, ErrControlBusy
		}
		mailbox.lastRefresh = now
		return yoto.StatusRequest(), nil
	}
	if consumesRevision(request.Action) && request.Revision == mailbox.used && mailbox.used != "" {
		return yoto.Command{}, ErrControlChanged
	}
	if request.Action == ActionVolumeSet {
		mailbox.volumeTarget = nil // an exact level replaces any pending step target
	}
	if request.Action != "volume_up" && request.Action != "volume_down" {
		return PlanControl(view, request)
	}
	return mailbox.planVolume(view, request)
}

func (mailbox *controlMailbox) planVolume(view Snapshot, request ControlRequest) (yoto.Command, error) {
	if mailbox.volumeTarget != nil && view.VolumeStep != nil && view.VolumeObservedAt == mailbox.volumeBase {
		step := *mailbox.volumeTarget
		view.VolumeStep = &step
	}
	command, err := PlanControl(view, request)
	if err == nil {
		target := *view.VolumeStep + 1
		if request.Action == "volume_down" {
			target = *view.VolumeStep - 1
		}
		mailbox.volumeTarget, mailbox.volumeBase = &target, view.VolumeObservedAt
	}
	return command, err
}

// Card starts and navigation stay one per data report: a repeated tap would
// restart the card. Pause, resume, stop, volume and timers may be sent again
// before the player reports; the dashboard tracks whether each one registered.
func consumesRevision(action string) bool {
	return action == "card_start" || action == "card_navigate"
}

func drainControlInput(state State, input sessionInput) (State, bool) {
	select {
	case <-input.lost:
		return state, true
	default:
	}
	for range 64 {
		select {
		case message := <-input.messages:
			state = Apply(state, message.packet, message.at)
		default:
			return state, false
		}
	}
	return state, true // A saturated inbox is not safe evidence for a command.
}
