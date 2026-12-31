package server

import (
	"context"
	"errors"

	"kitandbard/internal/actor"
)

// ParentCommandHook hears a parent's command from the dashboard, so a routine running on
// that player can tell it from the child's choice; Stop and Pause all cancel the run.
type ParentCommandHook func(ctx context.Context, playerID, action string)

// parentCommand reports a command that reached the broker, or may have.
func (a *accountHandlers) parentCommand(ctx context.Context, id, action string, err error) {
	if a.opts.ParentCommand != nil && (err == nil || errors.Is(err, actor.ErrControlUncertain)) {
		a.opts.ParentCommand(ctx, id, action)
	}
}
