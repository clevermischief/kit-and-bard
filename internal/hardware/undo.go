package hardware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"

	"kitandbard/internal/yoto"
)

type HardwareUndoPreview struct {
	Token         string       `json:"token"`
	PlayerID      string       `json:"player_id"`
	ChangedFields []string     `json:"changed_fields"`
	Restore       HardwareView `json:"restore"`
	SavedAt       int64        `json:"saved_at"`
}

type undoPlan struct {
	token, revision, hash string
	want                  yoto.DeviceConfig
}

func planToken(epoch, kind string, p *playerState) string {
	p.generation++
	sum := sha256.Sum256([]byte(epoch + ":" + kind + ":" + p.revision + ":" + strconv.FormatUint(p.generation, 10)))
	return hex.EncodeToString(sum[:])
}

func (s *Service) UndoPreview(ctx context.Context, id, revision string) (HardwareUndoPreview, error) {
	p, err := s.acquire(ctx, id)
	if err != nil {
		return HardwareUndoPreview{}, err
	}
	defer func() { <-p.gate }()
	cfg, err := s.readBaseline(ctx, id, p, revision)
	if err != nil {
		return HardwareUndoPreview{}, err
	}
	if s.opts.ReadUndo == nil {
		return HardwareUndoPreview{}, ErrUnavailable
	}
	record, err := s.opts.ReadUndo(ctx, id)
	if err != nil || !undoEligible(record, cfg) {
		return HardwareUndoPreview{}, ErrConflict
	}
	want := undoOverlay(cfg, record)
	token := planToken(s.opts.Epoch, "undo", p)
	p.undo = &undoPlan{token: token, revision: p.revision, hash: fingerprint(cfg), want: want}
	fields := []string{}
	for _, key := range undoKeys() {
		if _, ok := record.Before[key]; ok {
			fields = append(fields, key)
		}
	}
	restore := project(want)
	restore.PlayerID = id
	restore.Revision = revision
	restore.ReadAt = s.opts.Now().UnixMilli()
	return HardwareUndoPreview{Token: token, PlayerID: id, ChangedFields: fields, Restore: restore, SavedAt: record.At}, nil
}

func (s *Service) UndoApply(ctx context.Context, id, token string) (HardwareView, error) {
	p, err := s.acquire(ctx, id)
	if err != nil {
		return HardwareView{}, err
	}
	defer func() { <-p.gate }()
	plan := p.undo
	if plan == nil || token == "" || token != plan.token {
		return HardwareView{}, ErrConflict
	}
	p.undo = nil
	cfg, err := s.readBaseline(ctx, id, p, plan.revision)
	if err != nil || fingerprint(cfg) != plan.hash {
		return HardwareView{}, ErrConflict
	}
	return s.commit(ctx, id, p, mutation{before: cfg, want: plan.want})
}

func (s *Service) readBaseline(ctx context.Context, id string, p *playerState, revision string) (yoto.DeviceConfig, error) {
	if revision == "" || p.revision != revision || !s.valid(id, p.account) {
		return nil, ErrConflict
	}
	cfg, err := s.opts.Read(ctx, id)
	if err != nil {
		return nil, err
	}
	if !validConfig(cfg) || !s.valid(id, p.account) || fingerprint(cfg) != p.hash || ctx.Err() != nil {
		return nil, ErrConflict
	}
	return cfg, nil
}
