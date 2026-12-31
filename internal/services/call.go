package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	maxJSON  = 4 << 20 // a page of titles
	maxImage = 2 << 20 // a cover or a source's icon

	unreadWait = 5 * time.Second // a Retry-After that is not a number of seconds
)

// target is where one call goes and the key it carries.
type target struct {
	base base
	key  string
}

func (target) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// call is one request of the profile: a method, the path after the base as segments, and
// for a POST its JSON body.
type call struct {
	method   string
	segments []string
	query    url.Values
	body     any
	image    bool   // the answer is a picture, not JSON
	accept   string // the Accept header of an answer that is neither JSON nor a picture
}

// Image is a cover or a source's icon as the service sent it, already checked.
type Image struct {
	ContentType string
	Data        []byte
}

// caller makes every request to a connected service. It is the only code that writes the
// Authorization header, and it writes it only on a request to the saved base's origin.
type caller struct {
	http *http.Client
}

// do sends one call and returns the answer's body and type, or a Failure. Nothing of a
// transport error's text leaves this function, and of a refusal's body only its progress.
func (c caller) do(ctx context.Context, t target, in call) ([]byte, string, error) {
	resp, err := c.send(ctx, t, in)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	return readAnswer(resp, in.image)
}

// send makes one request and answers the response of a call that worked, whose body the
// caller closes. A refusal is a Failure, its body unread unless it asks the caller to come
// back, when it may say how far it is (progress.go).
func (c caller) send(ctx context.Context, t target, in call) (*http.Response, error) {
	address, err := t.base.address(in.query, in.segments...)
	if err != nil {
		return nil, err
	}
	var body io.Reader
	if in.body != nil {
		raw, err := json.Marshal(in.body)
		if err != nil {
			return nil, ErrInvalid
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, in.method, address, body)
	if err != nil || req.URL.Scheme+"://"+req.URL.Host != t.base.origin || !validKey(t.key) {
		return nil, ErrInvalid
	}
	req.Header.Set("Authorization", "Bearer "+t.key)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	switch {
	case in.image:
		req.Header.Set("Accept", "image/png, image/jpeg, image/webp")
	case in.accept != "":
		req.Header.Set("Accept", in.accept)
	}
	if in.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, transportFailure(err)
	}
	if code := statusFailure(resp.StatusCode); code != "" {
		defer func() { _ = resp.Body.Close() }()
		failure := Failure{Code: code}
		if resp.StatusCode == http.StatusConflict {
			failure.Wait = retryAfter(resp.Header.Get("Retry-After"))
		}
		if failure.Wait > 0 {
			failure.Progress = progressOf(resp.Body)
		}
		return nil, failure
	}
	return resp, nil
}

// retryAfter is how long a refusal asks the caller to wait, or 0 when it does not ask. It
// is held between a second and a minute, so a service can neither rush nor park a caller.
// A date, which no known service sends here, waits a few seconds.
func retryAfter(header string) time.Duration {
	header = strings.TrimSpace(header)
	if header == "" {
		return 0
	}
	seconds, err := strconv.ParseUint(header, 10, 31)
	if err != nil {
		return unreadWait
	}
	return min(max(time.Duration(seconds)*time.Second, time.Second), time.Minute)
}

// transportFailure names why no answer came, without the error's text: it holds the address.
func transportFailure(err error) Failure {
	var timeout interface{ Timeout() bool }
	switch {
	case errors.Is(err, errAddress):
		return Failure{Code: FailAddress}
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return Failure{Code: FailTimeout}
	default:
		return Failure{Code: FailUnreachable}
	}
}

// statusFailure maps a status to the contract's refusals, or "" for an answer. A redirect
// is a failure: the key is never carried to another place.
func statusFailure(status int) string {
	switch {
	case status >= 200 && status <= 299:
		return ""
	case status >= 300 && status <= 399:
		return FailRedirect
	case status == http.StatusBadRequest:
		return FailRefused
	case status == http.StatusUnauthorized:
		return FailKey
	case status == http.StatusForbidden:
		return FailGrant
	case status == http.StatusNotFound:
		return FailNotFound
	case status == http.StatusConflict:
		return FailListener
	case status == http.StatusUnprocessableEntity:
		return FailUnsupported
	case status >= 500:
		return FailUnavailable
	default:
		return FailAnswer
	}
}

// readAnswer reads a bounded body of the expected kind: JSON, or one of three picture types
// whose bytes are what the type says.
func readAnswer(resp *http.Response, image bool) ([]byte, string, error) {
	limit := int64(maxJSON)
	if image {
		limit = maxImage
	}
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || (image && !pictureType(media)) || (!image && media != "application/json") {
		return nil, "", Failure{Code: FailAnswer}
	}
	if resp.ContentLength > limit {
		return nil, "", Failure{Code: FailTooLarge}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, "", transportFailure(err)
	}
	if int64(len(data)) > limit {
		return nil, "", Failure{Code: FailTooLarge}
	}
	if image && http.DetectContentType(data) != media {
		return nil, "", Failure{Code: FailAnswer}
	}
	return data, media, nil
}

func pictureType(media string) bool {
	return media == "image/png" || media == "image/jpeg" || media == "image/webp"
}

// decode reads a JSON answer into a value, ignoring fields this caller does not know.
func decode(data []byte, into any) error {
	if err := json.Unmarshal(data, into); err != nil {
		return Failure{Code: FailAnswer}
	}
	return nil
}
