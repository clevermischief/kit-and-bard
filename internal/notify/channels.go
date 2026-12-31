package notify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// Channels lists every channel without its address or token.
func (s *Service) Channels(ctx context.Context) ([]Channel, error) {
	stored, err := s.opts.Repository.NotifyChannels(ctx)
	if err != nil {
		return nil, err
	}
	channels := make([]Channel, 0, len(stored))
	for _, row := range stored {
		channels = append(channels, s.public(row))
	}
	return channels, nil
}

func (s *Service) Create(ctx context.Context, in Input) (Channel, error) {
	if err := in.validate(true); err != nil {
		return Channel{}, err
	}
	existing, err := s.opts.Repository.NotifyChannels(ctx)
	if err != nil {
		return Channel{}, err
	}
	secret := Secret{URL: strings.TrimSpace(in.URL), Token: in.Token, Push: in.Keys}
	if in.Kind == KindWebPush {
		// Turning notifications on again in the same browser renews its channel.
		for _, row := range existing {
			if old, err := s.unseal(row.Sealed); row.Kind == KindWebPush && err == nil && old.URL == secret.URL {
				in.Revision = row.Revision
				return s.Update(ctx, row.ID, in)
			}
		}
	}
	if len(existing) >= MaxChannels {
		return Channel{}, ErrTooMany
	}
	row, err := s.row(in, secret)
	if err != nil {
		return Channel{}, err
	}
	id, err := s.opts.Repository.CreateNotifyChannel(ctx, row)
	if err != nil {
		return Channel{}, err
	}
	return s.channel(ctx, id)
}

// Update changes a channel. Its kind is fixed. A new address replaces the token too, so a
// saved token is never sent to a different server.
func (s *Service) Update(ctx context.Context, id int64, in Input) (Channel, error) {
	current, err := s.opts.Repository.NotifyChannel(ctx, id)
	if err != nil {
		return Channel{}, err
	}
	if in.Kind != current.Kind {
		return Channel{}, ErrInvalid
	}
	if err := in.validate(false); err != nil {
		return Channel{}, err
	}
	secret, err := s.unseal(current.Sealed)
	if err != nil && in.URL == "" {
		return Channel{}, err
	}
	switch {
	case in.URL != "":
		secret = Secret{URL: strings.TrimSpace(in.URL), Token: in.Token, Push: in.Keys}
	case in.ClearToken:
		secret.Token = ""
	case in.Token != "":
		secret.Token = in.Token
	}
	row, err := s.row(in, secret)
	if err != nil {
		return Channel{}, err
	}
	row.ID, row.Revision = id, in.Revision
	if err := s.opts.Repository.UpdateNotifyChannel(ctx, row); err != nil {
		return Channel{}, err
	}
	return s.channel(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.opts.Repository.DeleteNotifyChannel(ctx, id)
}

// Test sends one test alert now, ignoring quiet hours and subscriptions, without retries.
func (s *Service) Test(ctx context.Context, id int64) (Channel, error) {
	row, err := s.opts.Repository.NotifyChannel(ctx, id)
	if err != nil {
		return Channel{}, err
	}
	status := StatusInvalid
	if secret, err := s.unseal(row.Sealed); err == nil {
		status, _ = s.send(ctx, row.Kind, secret, Message{Event: eventTest, Key: eventTest,
			Title: s.text.Text("notify_test_title"), Body: s.text.Text("notify_test_body"), Priority: 3})
	}
	s.record(ctx, id, status)
	return s.channel(ctx, id)
}

func (s *Service) channel(ctx context.Context, id int64) (Channel, error) {
	row, err := s.opts.Repository.NotifyChannel(ctx, id)
	if err != nil {
		return Channel{}, err
	}
	return s.public(row), nil
}

func (s *Service) row(in Input, secret Secret) (Stored, error) {
	u, err := endpoint(in.Kind, secret.URL)
	if err != nil {
		return Stored{}, err
	}
	sealed, err := s.seal(secret)
	if err != nil {
		return Stored{}, err
	}
	events := in.Events
	if events == nil {
		events = []string{}
	}
	return Stored{Channel: Channel{Kind: in.Kind, Name: strings.TrimSpace(in.Name), Enabled: in.Enabled, Events: events, Host: u.Host}, Sealed: sealed}, nil
}

func (s *Service) public(row Stored) Channel {
	channel := row.Channel
	if secret, err := s.unseal(row.Sealed); err == nil {
		channel.HasToken = secret.Token != ""
		if row.Kind == KindWebPush {
			channel.EndpointID = endpointID(secret.URL)
		}
	}
	return channel
}

func (s *Service) seal(secret Secret) ([]byte, error) {
	plain, err := json.Marshal(secret)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	nonce := make([]byte, s.opts.Key.NonceSize())
	if _, err := io.ReadFull(s.opts.Random, nonce); err != nil {
		return nil, errors.New("cannot generate encryption nonce")
	}
	return s.opts.Key.Seal(nonce, nonce, plain, []byte(additionalData)), nil
}

func (s *Service) unseal(body []byte) (Secret, error) {
	n := s.opts.Key.NonceSize()
	if len(body) < n {
		return Secret{}, errors.New("invalid sealed notification channel")
	}
	plain, err := s.opts.Key.Open(nil, body[:n], body[n:], []byte(additionalData))
	defer clear(plain)
	var secret Secret
	if err != nil || json.Unmarshal(plain, &secret) != nil {
		return Secret{}, errors.New("cannot open notification channel; check the master key")
	}
	return secret, nil
}

// NotifySystem queues a Status page notice as a system alert. It never blocks, so the
// diagnostics service may call it while holding its lock.
func (s *Service) NotifySystem(notice string) {
	if msg, ok := s.systemMessage(notice); ok {
		s.Notify(msg)
	}
}

func (s *Service) systemMessage(notice string) (Message, bool) {
	msg := Message{Event: EventSystem, Key: EventSystem, Title: s.text.Text("notify_system_title"), Priority: 4}
	switch notice {
	case "dependency_unreachable", "resolver_unreachable":
		msg.Body = s.text.Text("notify_system_" + notice)
	case "recovered":
		msg.Body, msg.Priority = s.text.Text("notify_system_recovered"), 3
	default:
		return Message{}, false
	}
	return msg, true
}
