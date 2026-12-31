package hardware

import (
	"context"

	"kitandbard/internal/yoto"
)

type mutation struct {
	before, want yoto.DeviceConfig
	guard        func() bool
	remember     bool
}

func (s *Service) commit(ctx context.Context, id string, p *playerState, m mutation) (HardwareView, error) {
	guard := func() bool { return s.valid(id, p.account) && (m.guard == nil || m.guard()) }
	if !guard() || ctx.Err() != nil {
		return HardwareView{}, ErrUnavailable
	}
	if err := s.opts.Snapshot(ctx, id, s.opts.Now(), m.before); err != nil {
		return HardwareView{}, ErrUnavailable
	}
	record := newUndoRecord(m.before, m.want, s.opts.Now().UnixMilli())
	if err := s.saveUndo(ctx, id, record); err != nil {
		return HardwareView{}, ErrUnavailable
	}
	if !guard() || ctx.Err() != nil {
		return HardwareView{}, ErrUnavailable
	}
	p.revision = ""
	p.copy = nil
	p.undo = nil
	if err := s.opts.Write(ctx, id, m.want, p.account, guard); err != nil {
		return HardwareView{}, ErrUncertain
	}
	actual, err := s.verify(ctx, id, m, guard)
	if err != nil {
		return HardwareView{}, ErrUncertain
	}
	record.Confirmed = m.remember
	if m.remember {
		record.AfterHash = fingerprint(actual)
	} else {
		record = UndoRecord{}
	}
	if err := s.saveUndo(ctx, id, record); err != nil {
		return HardwareView{}, ErrUncertain
	}
	return s.decorateUndo(ctx, id, actual, s.issue(id, p, actual, p.account)), nil
}

func (s *Service) verify(ctx context.Context, id string, m mutation, guard func() bool) (yoto.DeviceConfig, error) {
	actual, err := s.opts.Read(ctx, id)
	if err != nil || !validConfig(actual) || !guard() || !equivalent(m.want, actual) || ctx.Err() != nil {
		return nil, ErrUncertain
	}
	return actual, nil
}

func (s *Service) saveUndo(ctx context.Context, id string, record UndoRecord) error {
	if s.opts.SaveUndo == nil {
		return nil
	}
	return s.opts.SaveUndo(ctx, id, record)
}
