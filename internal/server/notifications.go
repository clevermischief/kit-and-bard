package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kitandbard/internal/notify"
)

// NotificationSettings reads and saves quiet hours and battery alert times.
type NotificationSettings interface {
	Settings() notify.Settings
	Configure(context.Context, notify.Settings) (notify.Settings, error)
}

// NotificationChannels manages alert channels without exposing their secrets.
type NotificationChannels interface {
	Channels(context.Context) ([]notify.Channel, error)
	Create(context.Context, notify.Input) (notify.Channel, error)
	Update(context.Context, int64, notify.Input) (notify.Channel, error)
	Delete(context.Context, int64) error
	Test(context.Context, int64) (notify.Channel, error)
}

// NotificationPush gives browsers the Web Push key.
type NotificationPush interface {
	PushKey() string
}

// NotificationSource manages alert channels and settings.
type NotificationSource interface {
	NotificationSettings
	NotificationChannels
	NotificationPush
}

// Notifications is the settings page view: never a channel address or token. PushKey is
// the Web Push applicationServerKey, empty when the instance is not on https.
type Notifications struct {
	Settings notify.Settings  `json:"settings"`
	Channels []notify.Channel `json:"channels"`
	Events   []string         `json:"events"`
	PushKey  string           `json:"push_key"`
}

func (a *accountHandlers) notifications(w http.ResponseWriter, r *http.Request) {
	if a.opts.Notifications == nil {
		apiError(w, http.StatusServiceUnavailable, "notifications_unavailable")
		return
	}
	channels, err := a.opts.Notifications.Channels(r.Context())
	if err != nil {
		notificationError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, Notifications{Settings: a.opts.Notifications.Settings(), Channels: channels, Events: notify.Events(), PushKey: a.opts.Notifications.PushKey()})
}

func (a *accountHandlers) saveNotificationSettings(w http.ResponseWriter, r *http.Request) {
	if a.opts.Notifications == nil {
		apiError(w, http.StatusServiceUnavailable, "notifications_unavailable")
		return
	}
	var input notify.Settings
	if !readJSON(w, r, &input) {
		return
	}
	saved, err := a.opts.Notifications.Configure(r.Context(), input)
	if err != nil {
		notificationError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, saved)
}

func (a *accountHandlers) createNotificationChannel(w http.ResponseWriter, r *http.Request) {
	if a.opts.Notifications == nil {
		apiError(w, http.StatusServiceUnavailable, "notifications_unavailable")
		return
	}
	var input notify.Input
	if !readJSON(w, r, &input) {
		return
	}
	channel, err := a.opts.Notifications.Create(r.Context(), input)
	if err != nil {
		notificationError(w, err)
		return
	}
	replyJSON(w, http.StatusCreated, channel)
}

func (a *accountHandlers) updateNotificationChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := a.notificationChannelID(w, r)
	var input notify.Input
	if !ok || !readJSON(w, r, &input) {
		return
	}
	channel, err := a.opts.Notifications.Update(r.Context(), id, input)
	if err != nil {
		notificationError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, channel)
}

func (a *accountHandlers) deleteNotificationChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := a.notificationChannelID(w, r)
	if !ok {
		return
	}
	if err := a.opts.Notifications.Delete(r.Context(), id); err != nil {
		notificationError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// testNotificationChannel sends one test alert now; the reply carries the result.
func (a *accountHandlers) testNotificationChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := a.notificationChannelID(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	channel, err := a.opts.Notifications.Test(ctx, id)
	if err != nil {
		notificationError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, channel)
}

func (a *accountHandlers) notificationChannelID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if a.opts.Notifications == nil {
		apiError(w, http.StatusServiceUnavailable, "notifications_unavailable")
		return 0, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		apiError(w, http.StatusNotFound, "notification_channel_not_found")
		return 0, false
	}
	return id, true
}

func notificationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, notify.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid_notification")
	case errors.Is(err, notify.ErrNotFound):
		apiError(w, http.StatusNotFound, "notification_channel_not_found")
	case errors.Is(err, notify.ErrConflict):
		apiError(w, http.StatusConflict, "notification_channel_changed")
	case errors.Is(err, notify.ErrTooMany):
		apiError(w, http.StatusConflict, "too_many_notification_channels")
	default:
		apiError(w, http.StatusServiceUnavailable, "notifications_unavailable")
	}
}
