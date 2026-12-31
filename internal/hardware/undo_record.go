package hardware

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"

	"kitandbard/internal/yoto"
)

// UndoRecord is private rollback evidence, never a public API payload.
type UndoRecord struct {
	Before    yoto.DeviceConfig `json:"before"`
	AfterHash string            `json:"after_hash"`
	At        int64             `json:"at"`
	Confirmed bool              `json:"confirmed"`
}

func (UndoRecord) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

func newUndoRecord(before, after yoto.DeviceConfig, at int64) UndoRecord {
	values := make(yoto.DeviceConfig)
	for _, key := range undoKeys() {
		if string(before[key]) != string(after[key]) {
			values[key] = before[key]
		}
	}
	return UndoRecord{Before: values, At: at}
}

func undoKeys() []string {
	return []string{"maxVolumeLimit", "nightMaxVolumeLimit", "dayTime", "nightTime", "alarms"}
}

func undoEligible(record UndoRecord, cfg yoto.DeviceConfig) bool {
	if record.At <= 0 || !record.Confirmed || record.AfterHash != fingerprint(cfg) || len(record.Before) == 0 {
		return false
	}
	for key, value := range record.Before {
		if !validUndoField(key, value) || len(cfg[key]) == 0 {
			return false
		}
	}
	return true
}

func validUndoField(key string, raw json.RawMessage) bool {
	switch key {
	case "maxVolumeLimit", "nightMaxVolumeLimit":
		return volume(raw) != nil
	case "dayTime", "nightTime":
		return clock(raw) != nil
	case "alarms":
		_, ok := alarmStrings(yoto.DeviceConfig{"alarms": raw})
		return ok
	default:
		return false
	}
}

func (s *Service) decorateUndo(ctx context.Context, id string, cfg yoto.DeviceConfig, view HardwareView) HardwareView {
	if s.opts.ReadUndo == nil {
		return view
	}
	record, err := s.opts.ReadUndo(ctx, id)
	view.UndoStatus = "none"
	if err != nil {
		view.UndoStatus = "unavailable"
		return view
	}
	if record.At == 0 {
		return view
	}
	view.UndoAt = record.At
	view.UndoStatus = "changed"
	if !record.Confirmed {
		view.UndoStatus = "unconfirmed"
	}
	if undoEligible(record, cfg) {
		view.UndoStatus = "available"
	}
	return view
}

func ReadUndoRecord(ctx context.Context, root, id string) (UndoRecord, error) {
	if err := ctx.Err(); err != nil {
		return UndoRecord{}, err
	}
	dir, err := os.OpenRoot(snapshotDirectory(root, id))
	if os.IsNotExist(err) {
		return UndoRecord{}, nil
	}
	if err != nil {
		return UndoRecord{}, err
	}
	defer func() { _ = dir.Close() }()
	file, err := dir.Open("undo.json")
	if os.IsNotExist(err) {
		return UndoRecord{}, nil
	}
	if err != nil {
		return UndoRecord{}, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return UndoRecord{}, err
	}
	if info.Size() > 2*maxConfigBytes {
		return UndoRecord{}, ErrUnavailable
	}
	var record UndoRecord
	decoder := json.NewDecoder(io.LimitReader(file, 2*maxConfigBytes))
	if err := decoder.Decode(&record); err != nil {
		return UndoRecord{}, err
	}
	var extra json.RawMessage
	if decoder.Decode(&extra) != io.EOF || record.At < 0 {
		return UndoRecord{}, ErrUnavailable
	}
	return record, ctx.Err()
}

func SaveUndoRecord(ctx context.Context, root, id string, record UndoRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := snapshotDirectory(root, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	return atomicPrivateFile(ctx, filepath.Join(dir, "undo.json"), raw)
}

func undoOverlay(cfg yoto.DeviceConfig, record UndoRecord) yoto.DeviceConfig {
	next := maps.Clone(cfg)
	for key, value := range record.Before {
		next[key] = value
	}
	return next
}
