package server

import (
	"fmt"
	"net/http"
	"time"

	"kitandbard/internal/auth"
)

func (a *accountHandlers) playerEvents(w http.ResponseWriter, r *http.Request) {
	if a.opts.Players == nil {
		apiError(w, http.StatusServiceUnavailable, "players_unavailable")
		return
	}
	client, err := a.opts.Players.subscribe(r.Header.Get("Last-Event-ID"))
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "players_unavailable")
		return
	}
	defer a.opts.Players.unsubscribe(client)
	a.deliverPlayerEvents(w, r, client)
}

func (a *accountHandlers) deliverPlayerEvents(w http.ResponseWriter, r *http.Request, client *playerSubscription) {
	controller := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	if err := a.writeEvent(controller, w, playerEvent{kind: "", data: ": connected\n\n"}); err != nil {
		return
	}
	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-client.done:
			_ = a.writeEvent(controller, w, playerEvent{kind: "server-restarting", data: "{}"})
			return
		case <-heartbeat.C:
			if !a.streamAuthorized(r) {
				return
			}
			if a.writeEvent(controller, w, playerEvent{data: ": keepalive\n\n"}) != nil {
				return
			}
		case event := <-client.queue:
			if !a.sendPlayerEvent(r, event, controller, w) {
				return
			}
		}
	}
}

func (a *accountHandlers) sendPlayerEvent(r *http.Request, event playerEvent, controller *http.ResponseController, w http.ResponseWriter) bool {
	return a.streamAuthorized(r) && a.streamAccountAllowed(r, event) && a.writeEvent(controller, w, event) == nil
}

func (a *accountHandlers) streamAuthorized(r *http.Request) bool {
	if !a.adminEnabled() {
		return auth.LocalOwner().Role == "admin"
	}
	cookie, err := r.Cookie(a.cookieName())
	if err != nil {
		return false
	}
	// Do not reuse the principal cached by the request's initial middleware.
	principal, err := a.opts.Local.Identify(r.Context(), cookie.Value)
	return err == nil && principal.Role == "admin"
}

func (a *accountHandlers) streamAccountAllowed(r *http.Request, event playerEvent) bool {
	if event.kind == "health" {
		// A verdict holds no player data, and "Sign in again" must still arrive.
		return true
	}
	status, err := a.opts.Vault.Inspect(r.Context())
	if err != nil {
		return false
	}
	// Prevent replaying private frames from a previous sign-in after revocation.
	if status == "ok" || status == "refreshing" {
		return true
	}
	return event.data == `{"status":"`+status+`","players":[]}`
}

// writeFrame writes a comment, or an event. An event without an ID leaves out
// the id line: an empty one would reset the browser's resume point.
func writeFrame(w http.ResponseWriter, event playerEvent) error {
	var err error
	switch {
	case event.kind == "":
		_, err = fmt.Fprint(w, event.data)
	case event.id == "":
		_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.kind, event.data)
	default:
		_, err = fmt.Fprintf(w, "id: %s\nevent: %s\ndata: %s\n\n", event.id, event.kind, event.data)
	}
	return err
}

func (a *accountHandlers) writeEvent(controller *http.ResponseController, w http.ResponseWriter, event playerEvent) error {
	if err := controller.SetWriteDeadline(a.opts.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	if err := writeFrame(w, event); err != nil {
		return err
	}
	if err := controller.Flush(); err != nil {
		return err
	}
	// A pending read has no write deadline; each heartbeat/frame bounds its own
	// write. This replaces the server's ordinary 30-second response deadline.
	return controller.SetWriteDeadline(time.Time{})
}
