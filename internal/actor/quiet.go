package actor

import (
	"context"
	"log/slog"
	"time"

	"kitandbard/internal/yoto"
)

// QuietAfter is how long a playing player may send nothing before the spell is logged.
// A playing player sends events about every five seconds.
const QuietAfter = 30 * time.Second

// checkEvery spaces the quick checks a player is sent when its playing turns unknown.
const checkEvery = StatusAfterChange

// quietWatch follows one session's playing player for the quiet-spell log and the quick
// check. It keeps no history: the log lines are the record.
type quietWatch struct {
	logger   *slog.Logger
	lastKind yoto.Topic // the kind of the last packet heard
	quiet    time.Time  // the last packet before a logged quiet spell, or zero
	playing  bool       // the last projection said playing
	checked  time.Time  // the last quick check sent
}

// heard notes a packet. A player heard again after a logged quiet spell is logged with how
// long it was quiet and whether a connected service went on sending it its stream.
func (q *quietWatch) heard(before State, message receipt) {
	if !q.quiet.IsZero() {
		q.logger.Info("player heard again after a quiet spell", "player", before.identity.Name, "model", before.identity.Model,
			"quiet_seconds", int(message.at.Sub(q.quiet).Seconds()), "topic", string(message.packet.kind),
			"service_heard", before.serviceHeard.After(q.quiet))
		q.quiet = time.Time{}
	}
	q.lastKind = message.packet.kind
}

// tick logs a playing player that has sent nothing for QuietAfter, once per spell.
func (q *quietWatch) tick(s State, now time.Time) {
	if !q.quiet.IsZero() || s.disconnected || s.lastPacket.IsZero() || s.playback.value != "playing" || now.Sub(s.lastPacket) < QuietAfter {
		return
	}
	q.quiet = s.lastPacket
	q.logger.Info("player went quiet while playing", "player", s.identity.Name, "model", s.identity.Model,
		"last_topic", string(q.lastKind), "streaming", s.streaming.value, "service_heard", serviceHears(s, now))
}

// check asks the player for its whole state at once when a play it was reporting turns
// unknown, so a passing doubt is settled in seconds rather than at the next regular ask.
// It is sent at most every checkEvery.
func (q *quietWatch) check(ctx context.Context, conn Connection, s State, view Snapshot, now time.Time) error {
	was := q.playing
	q.playing = view.Playback == "playing"
	if !was || view.Playback != "unknown" || now.Sub(q.checked) < checkEvery {
		return nil
	}
	q.checked = now
	cause := "reported"
	if view.Connection != "online" {
		cause = "lapsed"
	}
	q.logger.InfoContext(ctx, "player playing turned unknown", "player", s.identity.Name, "model", s.identity.Model, "cause", cause,
		"quiet_seconds", int(now.Sub(s.lastPacket).Seconds()), "service_heard", serviceHears(s, now))
	return requestState(ctx, conn, true)
}
