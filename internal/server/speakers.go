package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/apikey"
)

// The speaker-controller contract: three calls a speaker bridge makes to
// start or stop a speaker on one of its stream addresses. The contract names no product, so
// other controllers can offer it too. Herald implements it on the key's players.

// Speaker is one player as the contract sees it. Playing is "idle", "stream" or "other";
// StreamURL is the stream playing, for a key that may see cards.
type Speaker struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Online    bool   `json:"online"`
	Playing   string `json:"playing"`
	StreamURL string `json:"stream_url"`
}

type SpeakerList struct {
	Speakers []Speaker `json:"speakers"`
}

// SpeakerPlay asks a speaker to play a stream address. Occupancy is "takeover" (the default)
// or "if_idle", which asks for a refusal instead of interrupting what is playing.
type SpeakerPlay struct {
	StreamURL string `json:"stream_url"`
	Occupancy string `json:"occupancy,omitempty"`
}

// SpeakerResult answers play and stop: "sent".
type SpeakerResult struct {
	Result string `json:"result"`
}

type streamAddress interface {
	Address(ctx context.Context, card, chapter, track string) (string, error)
}

func (a *accountHandlers) speakersRoute(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	_, players := a.heraldPlayers(ctx, j)
	addresses, _ := a.opts.Streams.(streamAddress)
	out := SpeakerList{Speakers: make([]Speaker, 0, len(players))}
	for _, p := range players {
		s := Speaker{ID: p.ID, Name: p.Name, Online: p.Online, Playing: "idle"}
		if p.Online && p.Playback == "playing" {
			s.Playing, s.StreamURL = speakerPlaying(ctx, addresses, p)
		}
		if !j.Allows(apikey.PermCardsRead) {
			s.StreamURL = ""
		}
		out.Speakers = append(out.Speakers, s)
	}
	replyJSON(w, http.StatusOK, out)
}

// speakerPlaying says whether a playing player plays a stream track, and its address.
func speakerPlaying(ctx context.Context, addresses streamAddress, p HeraldPlayer) (string, string) {
	if addresses == nil || p.CardID == "" {
		return "other", ""
	}
	raw, err := addresses.Address(ctx, p.CardID, p.ChapterKey, p.TrackKey)
	if err != nil {
		return "other", ""
	}
	return "stream", raw
}

func (a *accountHandlers) speakerPlayRoute(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	var input SpeakerPlay
	if !readJSON(w, r, &input) {
		return
	}
	if input.Occupancy != "" && input.Occupancy != "takeover" && input.Occupancy != "if_idle" {
		apiError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	a.speakerCommand(w, r, j, HeraldCommand{Action: "play_stream", StreamURL: input.StreamURL, onlyIfIdle: input.Occupancy == "if_idle"})
}

func (a *accountHandlers) speakerStopRoute(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	var input struct{}
	if !readJSON(w, r, &input) {
		return
	}
	a.speakerCommand(w, r, j, HeraldCommand{Action: "stop"})
}

// speakerCommand runs the command as Herald does and answers in the contract's terms.
func (a *accountHandlers) speakerCommand(w http.ResponseWriter, r *http.Request, j apikey.Key, input HeraldCommand) {
	if err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(55 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		apiError(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	answer := &capturedAnswer{header: http.Header{}, status: http.StatusOK}
	a.keyCommand(answer, r, j, r.PathValue("id"), input)
	if answer.status == http.StatusAccepted {
		replyJSON(w, http.StatusOK, SpeakerResult{Result: "sent"})
		return
	}
	var failure struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(answer.body, &failure)
	if after := answer.header.Get("Retry-After"); after != "" {
		w.Header().Set("Retry-After", after)
	}
	status, code := speakerError(answer.status, failure.Error)
	apiError(w, status, code)
}

// speakerError puts Herald's refusals in the contract's words; anything else passes as it is.
func speakerError(status int, code string) (int, string) {
	switch code {
	case "player_asleep":
		return http.StatusConflict, "offline"
	case "player_not_allowed", "card_not_allowed", "control_off", "permission_missing":
		return http.StatusForbidden, "not_allowed"
	case "no_card_for_stream":
		return http.StatusNotFound, "no_source"
	case "key_paused", "key_closed":
		return http.StatusConflict, "closed"
	case "":
		return http.StatusServiceUnavailable, "unavailable"
	}
	return status, code
}

// capturedAnswer holds a handler's answer so it can be given in other words.
type capturedAnswer struct {
	header http.Header
	status int
	body   []byte
}

func (c *capturedAnswer) Header() http.Header    { return c.header }
func (c *capturedAnswer) WriteHeader(status int) { c.status = status }
func (c *capturedAnswer) Write(b []byte) (int, error) {
	c.body = append(c.body, b...)
	return len(b), nil
}

// replay writes the held answer as it was.
func (c *capturedAnswer) replay(w http.ResponseWriter) {
	for name, values := range c.header {
		w.Header()[name] = values
	}
	w.WriteHeader(c.status)
	_, _ = w.Write(c.body)
}
