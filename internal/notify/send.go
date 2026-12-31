package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// UserAgent identifies alert deliveries.
const UserAgent = "KitAndBard-Notify"

// Delivery statuses shown on the channel; they never include the address or response body.
const (
	StatusSent        = "sent"
	StatusUnreachable = "unreachable"
	StatusTimeout     = "timeout"
	StatusRejected    = "rejected" // 4xx other than 429: fix the channel, do not retry
	StatusServerError = "server_error"
	StatusInvalid     = "invalid_channel"
	StatusGone        = "gone" // Web Push: the browser's subscription ended (404/410)
)

// send makes one delivery attempt and reports whether a later retry could help.
func (s *Service) send(ctx context.Context, kind string, secret Secret, msg Message) (status string, retry bool) {
	var request *http.Request
	var err error
	switch {
	case kind != KindWebPush:
		request, err = buildRequest(ctx, kind, secret, msg)
	case s.opts.Pusher == nil:
		err = ErrInvalid // the instance is no longer on https
	default:
		request, err = s.opts.Pusher.pushRequest(ctx, secret, msg, s.opts.Now())
	}
	if err != nil {
		return StatusInvalid, false
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	response, err := s.opts.Client.Do(request.WithContext(ctx))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return StatusTimeout, true
		}
		return StatusUnreachable, true
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<10))
	_ = response.Body.Close()
	switch code := response.StatusCode; {
	case code >= 200 && code < 300:
		return StatusSent, false
	case kind == KindWebPush && (code == http.StatusNotFound || code == http.StatusGone):
		return StatusGone, false
	case code == http.StatusTooManyRequests:
		return "http_429", true
	case code >= 500:
		return StatusServerError, true
	default:
		return StatusRejected, false
	}
}

func buildRequest(ctx context.Context, kind string, secret Secret, msg Message) (*http.Request, error) {
	u, err := endpoint(kind, secret.URL)
	if err != nil {
		return nil, err
	}
	var payload any
	switch kind {
	case KindNtfy:
		// JSON publishing posts to the server root with the topic in the body, which keeps
		// non-ASCII titles out of HTTP headers.
		path := strings.Trim(u.Path, "/")
		cut := strings.LastIndex(path, "/")
		topic := path[cut+1:]
		u.Path = "/" + path[:max(cut, 0)]
		payload = map[string]any{"topic": topic, "title": msg.Title, "message": msg.Body, "priority": msg.Priority, "tags": []string{tag(msg.Event)}}
	case KindWebhook:
		payload = map[string]any{"source": "kitandbard", "event": msg.Event, "title": msg.Title, "message": msg.Body, "priority": msg.Priority}
	case KindApprise:
		payload = map[string]any{"title": msg.Title, "body": msg.Body, "type": appriseType(msg.Priority), "format": "text"}
	default:
		return nil, ErrInvalid
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", UserAgent)
	if secret.Token != "" {
		request.Header.Set("Authorization", "Bearer "+secret.Token)
	}
	return request, nil
}

func tag(event string) string {
	switch event {
	case EventBatteryEvening, EventBatteryMorning:
		return "battery"
	case EventSystem, EventRoutineStream:
		return "warning"
	default:
		return "bell"
	}
}

func appriseType(priority int) string {
	switch {
	case priority >= 5:
		return "failure"
	case priority >= 4:
		return "warning"
	default:
		return "info"
	}
}
