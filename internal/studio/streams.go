package studio

import (
	"context"
	"errors"
	"net/url"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/streams"
)

// ErrNoStreamCheck means the service was built without a stream checker.
var ErrNoStreamCheck = errors.New("stream check unavailable")

// StreamCheck is a stream address checked as the player would fetch it, with the
// address the parent's own device can play to listen.
type StreamCheck struct {
	streams.Checked
	ListenURL   string // the stream after any playlist; "" when nothing playable was found
	Inline      bool   // the page may play ListenURL itself (https)
	HomeNetwork bool   // a home-network address
}

// CheckStream checks an address the parent typed into a draft. fresh asks again unless
// the last check is only seconds old.
func (s *Service) CheckStream(ctx context.Context, raw string, fresh bool) (StreamCheck, error) {
	if s.opts.Streams == nil {
		return StreamCheck{}, ErrNoStreamCheck
	}
	probe := builder.Draft{Title: "x", Items: []builder.Item{{Title: "x", Stream: &builder.Stream{URL: raw}}}}
	if len(builder.Validate(probe, s.limits)) > 0 {
		return StreamCheck{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	checked := s.opts.Streams.Check(ctx, raw, fresh)
	listen := raw
	if checked.Playlist {
		listen = checked.Target
	}
	if checked.Status != "up" {
		listen = ""
	}
	checked.Target = ""
	result := StreamCheck{Checked: checked, ListenURL: listen, HomeNetwork: streams.HomeNetwork(hostOf(raw))}
	if u, err := url.Parse(listen); err == nil && u.Scheme == "https" {
		result.Inline = true
	}
	return result, nil
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
