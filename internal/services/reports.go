package services

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"time"
)

// The listening-reports profile, major 1: Kit & Bard tells the service a title was
// heard somewhere else, such as on a card copied from it, so the service can keep its own
// stats. Only a key granted "listening" may send them; a person allows it on the service.

const (
	reportsProfile = "listening-reports"
	// GrantListening is the grant that lets a key send listening reports.
	GrantListening = "listening"

	maxReportParts = 2000
)

// ListeningReport is one stretch of listening on a title's timeline, in seconds. ID is the
// caller's: sending the same report again does nothing at the service.
type ListeningReport struct {
	ID            string
	Listener      string // one of the title's listener ids, or "" when it lists none
	Started       time.Time
	Ended         time.Time
	From          float64
	To            float64
	Heard         float64
	FinishedParts []int
	Finished      bool
	Inferred      bool // judged heard while the player was out of reach, not seen
}

func (ListeningReport) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

type wireReport struct {
	ID            string  `json:"id"`
	Listener      string  `json:"listener,omitempty"`
	StartedAt     string  `json:"started_at"`
	EndedAt       string  `json:"ended_at"`
	FromSeconds   float64 `json:"from_seconds"`
	ToSeconds     float64 `json:"to_seconds"`
	HeardSeconds  float64 `json:"heard_seconds"`
	FinishedParts []int   `json:"finished_parts"`
	Finished      bool    `json:"finished"`
	Inferred      bool    `json:"inferred"`
}

type wireAccepted struct {
	Accepted bool `json:"accepted"`
}

// wire checks a report as the contract does before it is sent: times in order, positions
// in order and not negative, heard time no more than the time between.
func (r ListeningReport) wire() (wireReport, error) {
	if !validID(r.ID) || (r.Listener != "" && !validID(r.Listener)) || r.Started.IsZero() || r.Ended.Before(r.Started) ||
		r.From < 0 || r.To < r.From || r.Heard < 0 || r.Heard > r.Ended.Sub(r.Started).Seconds()+1 || len(r.FinishedParts) > maxReportParts {
		return wireReport{}, ErrInvalid
	}
	parts := slices.Clone(r.FinishedParts)
	if parts == nil {
		parts = []int{}
	}
	return wireReport{ID: r.ID, Listener: r.Listener, StartedAt: r.Started.UTC().Format(time.RFC3339), EndedAt: r.Ended.UTC().Format(time.RFC3339),
		FromSeconds: roundSeconds(r.From), ToSeconds: roundSeconds(r.To), HeardSeconds: roundSeconds(r.Heard), FinishedParts: parts,
		Finished: r.Finished, Inferred: r.Inferred}, nil
}

// report sends one report. 202 is a new one and 200 one the service already had; both
// mean done.
func (c catalog) report(ctx context.Context, t target, item string, r ListeningReport) error {
	body, err := r.wire()
	if err != nil {
		return err
	}
	data, _, err := c.do(ctx, t, call{method: http.MethodPost, segments: []string{"items", item, "listening"}, body: body})
	if err != nil {
		return err
	}
	var w wireAccepted
	if err := decode(data, &w); err != nil || !w.Accepted {
		return Failure{Code: FailAnswer}
	}
	return nil
}

// ReportListening tells a service one stretch of a title was heard. It sends only when the
// connection lists listening-reports and the key was granted listening.
func (s *Service) ReportListening(ctx context.Context, id int64, item string, r ListeningReport) error {
	row, err := s.store.ConnectedService(ctx, id)
	if err != nil {
		return err
	}
	if !row.Reports {
		return Failure{Code: FailGrant}
	}
	t, err := s.grantedTarget(ctx, id, item, "", GrantListening)
	if err != nil {
		return err
	}
	return s.note(id, "report", s.catalog.report(ctx, t, item, r))
}
