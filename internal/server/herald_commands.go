package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/apikey"
	"kitandbard/internal/commandlog"
	"kitandbard/internal/streams"
	"kitandbard/internal/yoto"
)

// HeraldCommand is one command from a key. Actions: play (card_id, optional
// chapter_key, optional person_id: the child chosen under Who's listening, which History
// saves as who listened), pause, resume, stop, previous, next, restart, volume_up, volume_down and
// volume_set (level 0-16). The server uses the player's current state, so whatever was
// pressed last wins, on the player or through Herald.
// play_stream (stream_url, optional card_id) starts the household card whose stream track
// is exactly that address.
type HeraldCommand struct {
	Action     string            `json:"action"`
	StreamURL  string            `json:"stream_url,omitempty"`
	CardID     string            `json:"card_id,omitempty"`
	ChapterKey string            `json:"chapter_key,omitempty"`
	Level      *int64            `json:"level,omitempty"`
	Seconds    *int64            `json:"seconds,omitempty"` // sleep_timer: 0-43200, 0 clears
	Color      *actor.LightColor `json:"color,omitempty"`   // night_light: v3 players only
	PersonID   int64             `json:"person_id,omitempty"`

	onlyIfIdle bool `json:"-"` // the caller asked to be refused rather than interrupt a playing player
}

var errKeyRefused = errors.New("key command refused")

// commandPermission names the parent's switch each action needs.
func commandPermission(input HeraldCommand) (string, bool) {
	switch input.Action {
	case "play", "play_stream":
		return playControl(input)
	case "pause", "resume":
		return apikey.ControlPause, true
	case "stop":
		return apikey.ControlStop, true
	case "previous", "next":
		return apikey.ControlSkip, true
	case "restart":
		return apikey.ControlRestart, true
	case "volume_up", "volume_down":
		return apikey.ControlVolume, true
	case actor.ActionVolumeSet:
		return apikey.ControlVolume, input.Level != nil && *input.Level >= 0 && *input.Level <= 16
	}
	return extraControl(input)
}

// extraControl names the permission of a player extra: the sleep timer and night light.
func extraControl(input HeraldCommand) (string, bool) {
	switch input.Action {
	case "sleep_timer":
		return apikey.PermSleepTimer, input.Seconds != nil && *input.Seconds >= 0 && *input.Seconds <= 43200
	case "night_light":
		return apikey.PermNightLight, input.Color != nil
	}
	return "", false
}

// playControl names the switch a play needs: a chapter needs its own.
func playControl(input HeraldCommand) (string, bool) {
	switch {
	case input.Action == "play_stream":
		return apikey.ControlPlay, input.StreamURL != "" && len(input.StreamURL) <= 4096 && len(input.CardID) <= 32
	case input.ChapterKey != "":
		return apikey.ControlChapter, input.CardID != "" && len(input.ChapterKey) <= 128
	}
	return apikey.ControlPlay, input.CardID != "" && len(input.CardID) <= 32
}

// commandFieldsFit refuses fields the action does not take: a card, chapter and child only
// with play, a level only with volume_set.
func commandFieldsFit(input HeraldCommand) bool {
	if (input.Seconds != nil) != (input.Action == "sleep_timer") || (input.Color != nil) != (input.Action == "night_light") {
		return false
	}
	if input.Action == "play_stream" {
		return input.ChapterKey == "" && input.PersonID == 0 && input.Level == nil
	}
	if input.StreamURL != "" || input.Action != "play" && (input.CardID != "" || input.ChapterKey != "" || input.PersonID != 0) {
		return false
	}
	return input.Action == actor.ActionVolumeSet || input.Level == nil
}

func (a *accountHandlers) heraldCommand(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	var input HeraldCommand
	if !readJSON(w, r, &input) {
		return
	}
	a.keyCommand(w, r, j, r.PathValue("id"), input)
}

// keyCommand checks and sends one command for a key and answers it. Kit & Bard does not
// arbitrate: what the key may send goes to the player as it is.
func (a *accountHandlers) keyCommand(w http.ResponseWriter, r *http.Request, j apikey.Key, id string, input HeraldCommand) {
	detail := commandlog.CommandDetail{CardID: input.CardID, ChapterKey: input.ChapterKey, Level: input.Level, Seconds: input.Seconds, StreamHost: commandlog.StreamHost(input.StreamURL)}
	refuse := func(status int, code string) {
		apiError(w, status, code)
		if code != "rate_limited" { // a flood is throttled, not written down line by line
			a.recordRefusal(r.Context(), id, input.Action, detail, code)
		}
	}
	control, ok := commandPermission(input)
	if !ok || !commandFieldsFit(input) {
		refuse(http.StatusBadRequest, "invalid_command")
		return
	}
	if input.PersonID < 0 || input.PersonID != 0 && !j.ShowsPerson(input.PersonID) {
		refuse(http.StatusNotFound, "person_not_allowed")
		return
	}
	if code, status := a.controlAdmits(j, control); code != "" {
		refuse(status, code)
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(55 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		apiError(w, http.StatusServiceUnavailable, "player_controls_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	// A command that reached the player is logged on its way there; one refused before
	// that is logged here.
	if result, sent := a.sendKeyCommand(ctx, w, j, id, input); !sent {
		a.recordRefusal(ctx, id, input.Action, detail, result)
	}
}

// controlAdmits checks the switch, the schedule and the rate limit, in that order.
func (a *accountHandlers) controlAdmits(j apikey.Key, control string) (string, int) {
	switch {
	case !j.Allows(control):
		return "control_off", http.StatusForbidden
	case j.Paused:
		return "key_paused", http.StatusConflict
	case !j.Open(a.opts.Now(), a.householdLocation()):
		return "key_closed", http.StatusConflict
	case !a.keyLimits.commandAllowed(j.ID, a.opts.Now()):
		return "rate_limited", http.StatusTooManyRequests
	}
	return "", 0
}

// sendKeyCommand answers the request. It reports whether the command went to the
// player, and the refusal code when it did not.
func (a *accountHandlers) sendKeyCommand(ctx context.Context, w http.ResponseWriter, j apikey.Key, id string, input HeraldCommand) (string, bool) {
	refuse := func(status int, code string) (string, bool) {
		apiError(w, status, code)
		return code, false
	}
	if a.opts.Commands == nil || a.opts.Players == nil || a.opts.Inspector == nil {
		return refuse(http.StatusServiceUnavailable, "player_controls_unavailable")
	}
	player, ok := keyPlayer(a.opts.Players.Current(), j, id)
	if !ok {
		return refuse(http.StatusNotFound, "player_not_allowed")
	}
	if status, err := a.opts.Vault.Inspect(ctx); err != nil || (status != "ok" && status != "refreshing") {
		return refuse(http.StatusConflict, "player_controls_unavailable")
	}
	if code := playerRefusal(player, input); code != "" {
		return refuse(http.StatusConflict, code)
	}
	request, code, err := a.keyRequest(ctx, j, player, input)
	if errors.Is(err, errKeyRefused) {
		return refuse(http.StatusConflict, code)
	}
	if err != nil {
		if code == "card_not_allowed" || code == "no_card_for_stream" {
			return refuse(http.StatusNotFound, code)
		}
		cardDetailError(w, err)
		return "card_unavailable", false
	}
	a.sendKeyRequest(ctx, w, j, id, request)
	return "", true
}

// playerRefusal says why the player cannot take the command now, or nothing when it can.
func playerRefusal(player PlayerView, input HeraldCommand) string {
	if player.Connection != "online" || len(player.ControlRevision) != 64 {
		return "player_asleep"
	}
	if input.onlyIfIdle && player.Playback == "playing" {
		return "in_use"
	}
	return ""
}

// sendKeyRequest sends a checked command and answers it. A jukebox press is the child's
// choice: a running routine stands back, as for a card put in. Another key's command
// is a parent pressing the button now.
func (a *accountHandlers) sendKeyRequest(ctx context.Context, w http.ResponseWriter, j apikey.Key, id string, request actor.ControlRequest) {
	err := a.opts.Commands.Command(ctx, id, request)
	if !j.IsJukebox() {
		a.parentCommand(ctx, id, request.Action, err)
	}
	if err != nil {
		commandError(w, err)
		return
	}
	replyJSON(w, http.StatusAccepted, PlayerCommandReceipt{Status: "sent"})
}

func keyPlayer(fleet PlayerList, j apikey.Key, id string) (PlayerView, bool) {
	if fleet.Status != "ready" || !j.HasPlayer(id) {
		return PlayerView{}, false
	}
	for _, p := range fleet.Players {
		if p.ID == id {
			return p, true
		}
	}
	return PlayerView{}, false
}

// heraldRequest builds the actor request at the player's current revision.
func (a *accountHandlers) keyRequest(ctx context.Context, j apikey.Key, p PlayerView, input HeraldCommand) (actor.ControlRequest, string, error) {
	request := actor.ControlRequest{Action: input.Action, Revision: p.ControlRevision, Level: input.Level, Seconds: input.Seconds, Color: input.Color}
	switch input.Action {
	case "play":
		selection, code, err := a.cardSelectionFor(ctx, j, input)
		if err != nil {
			return request, code, err
		}
		request.Action, request.Start, request.Listener = "card_start", &selection, input.PersonID
	case "play_stream":
		selection, code, err := a.streamSelection(ctx, j, input)
		if err != nil {
			return request, code, err
		}
		request.Action, request.Start = "card_start", &selection
	case "previous", "next", "restart":
		if _, ok := navigationPlayer(PlayerList{Status: "ready", Players: []PlayerView{p}}, p.ID, p.ControlRevision); !ok {
			return request, "nothing_playing", errKeyRefused
		}
		selection, err := a.prepareNavigation(ctx, p, PlayerNavigationRequest{Action: input.Action})
		if err != nil {
			return request, "nothing_playing", errKeyRefused
		}
		request.Action, request.Start = "card_navigate", &selection
	}
	if !actor.ValidControlRequest(request) {
		return request, "invalid_command", errKeyRefused
	}
	return request, "", nil
}

// cardSelectionFor starts one of the key's cards, at a chapter's first track when one
// is chosen; without one the player does what it does with any card.
func (a *accountHandlers) cardSelectionFor(ctx context.Context, j apikey.Key, input HeraldCommand) (yoto.CardSelection, string, error) {
	card, ok, err := a.keyCard(ctx, j, input.CardID)
	if err != nil {
		return yoto.CardSelection{}, "card_unavailable", err
	}
	if !ok {
		return yoto.CardSelection{}, "card_not_allowed", errors.New("card not allowed")
	}
	detail, err := a.opts.Inspector.Detail(ctx, card.ID)
	if err != nil {
		return yoto.CardSelection{}, "card_unavailable", err
	}
	selection := yoto.CardSelection{CardID: card.ID, Revision: detail.Revision}
	if input.ChapterKey != "" {
		for _, chapter := range detail.Chapters {
			if chapter.Key == input.ChapterKey && len(chapter.Tracks) > 0 {
				selection.ChapterKey, selection.TrackKey = chapter.Key, chapter.Tracks[0].Key
			}
		}
		if selection.ChapterKey == "" {
			return selection, "chapter_unavailable", errKeyRefused
		}
	}
	return selection, "", a.opts.Inspector.ValidateSelection(ctx, selection)
}

type streamFinder interface {
	Find(ctx context.Context, refs []streams.Ref, raw string) []streams.Ref
}

var errNoStreamCard = errors.New("no card for this stream")

// streamSelection starts the key's card whose stream track is exactly the address: a speaker
// bridge names its stream, not a card. A player plays a stream with no card,
// but the command form for that is not captured yet; until it is, the household's
// stream card for the address is started, the form verified on the players.
func (a *accountHandlers) streamSelection(ctx context.Context, j apikey.Key, input HeraldCommand) (yoto.CardSelection, string, error) {
	index, indexed := a.opts.Library.(streamIndex)
	finder, finds := a.opts.Streams.(streamFinder)
	if !indexed || !finds {
		return yoto.CardSelection{}, "no_card_for_stream", errNoStreamCard
	}
	tracks, err := index.StreamTracks(ctx)
	if err != nil {
		return yoto.CardSelection{}, "card_unavailable", err
	}
	refs := make([]streams.Ref, len(tracks))
	for i, track := range tracks {
		refs[i] = streams.Ref{Card: track.Card, Chapter: track.Chapter, Track: track.Track}
	}
	cards, err := a.keyCards(ctx, j)
	if err != nil {
		return yoto.CardSelection{}, "card_unavailable", err
	}
	mine := map[string]bool{}
	for _, card := range cards {
		mine[card.ID] = true
	}
	found := slices.DeleteFunc(finder.Find(ctx, refs, input.StreamURL), func(ref streams.Ref) bool {
		return !mine[ref.Card] || input.CardID != "" && ref.Card != input.CardID
	})
	if len(found) == 0 {
		return yoto.CardSelection{}, "no_card_for_stream", errNoStreamCard
	}
	if slices.ContainsFunc(found, func(ref streams.Ref) bool { return ref.Card != found[0].Card }) {
		return yoto.CardSelection{}, "stream_ambiguous", errKeyRefused
	}
	detail, err := a.opts.Inspector.Detail(ctx, found[0].Card)
	if err != nil {
		return yoto.CardSelection{}, "card_unavailable", err
	}
	selection := yoto.CardSelection{CardID: found[0].Card, ChapterKey: found[0].Chapter, TrackKey: found[0].Track, Revision: detail.Revision}
	return selection, "", a.opts.Inspector.ValidateSelection(ctx, selection)
}
