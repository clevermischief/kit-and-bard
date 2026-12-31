package hardware

import (
	"context"
	"slices"
)

// Pair locks follow one order, including copies in opposite directions.
func (s *Service) pair(ctx context.Context, source, target string) (map[string]*playerState, func(), error) {
	if source == target || source == "" || target == "" {
		return nil, nil, ErrInvalid
	}
	ids := []string{source, target}
	slices.Sort(ids)
	first, err := s.acquire(ctx, ids[0])
	if err != nil {
		return nil, nil, err
	}
	second, err := s.acquire(ctx, ids[1])
	if err != nil {
		<-first.gate
		return nil, nil, err
	}
	release := func() { <-second.gate; <-first.gate }
	return map[string]*playerState{ids[0]: first, ids[1]: second}, release, nil
}

func (s *Service) CopyPreview(ctx context.Context, source string, input HardwareCopyRequest) (HardwareCopyPreview, error) {
	states, release, err := s.pair(ctx, source, input.TargetID)
	if err != nil {
		return HardwareCopyPreview{}, err
	}
	defer release()
	src, dst := states[source], states[input.TargetID]
	cfg, err := s.readBaseline(ctx, source, src, input.Revision)
	if err != nil {
		return HardwareCopyPreview{}, err
	}
	alarms, err := selectedAlarms(cfg, input.Indices)
	if err != nil {
		return HardwareCopyPreview{}, err
	}
	current, err := s.opts.Read(ctx, input.TargetID)
	if err != nil {
		return HardwareCopyPreview{}, err
	}
	if !validConfig(current) || !s.valid(source, src.account) || !s.valid(input.TargetID, src.account) {
		return HardwareCopyPreview{}, ErrUnavailable
	}
	want, preview, err := copyAlarms(current, alarms)
	if err != nil {
		return HardwareCopyPreview{}, err
	}
	s.issue(input.TargetID, dst, current, src.account)
	preview.SourceID, preview.TargetID = source, input.TargetID
	if len(preview.Added) == 0 {
		return preview, nil
	}
	preview.Token = planToken(s.opts.Epoch, "copy:"+source, dst)
	dst.copy = &copyPlan{token: preview.Token, sourceID: source, sourceRevision: src.revision, targetRevision: dst.revision, sourceHash: fingerprint(cfg), want: want}
	return preview, nil
}

func (s *Service) CopyApply(ctx context.Context, source string, input HardwareCopyApply) (HardwareView, error) {
	states, release, err := s.pair(ctx, source, input.TargetID)
	if err != nil {
		return HardwareView{}, err
	}
	defer release()
	src, dst := states[source], states[input.TargetID]
	plan := dst.copy
	if plan == nil || input.Token == "" || input.Token != plan.token || plan.sourceID != source {
		return HardwareView{}, ErrConflict
	}
	dst.copy = nil
	cfg, err := s.readBaseline(ctx, source, src, plan.sourceRevision)
	if err != nil || fingerprint(cfg) != plan.sourceHash {
		return HardwareView{}, ErrConflict
	}
	before, err := s.readBaseline(ctx, input.TargetID, dst, plan.targetRevision)
	if err != nil {
		return HardwareView{}, err
	}
	guard := func() bool { return s.valid(source, src.account) && src.revision == plan.sourceRevision }
	return s.commit(ctx, input.TargetID, dst, mutation{before: before, want: plan.want, guard: guard, remember: true})
}
