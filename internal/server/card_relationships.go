package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"kitandbard/internal/relationships"
)

type RelationshipSource interface {
	Relationships(context.Context, string, int64) (relationships.RelationshipView, error)
	ChangeRelationships(context.Context, relationships.RelationshipChange, int64) (relationships.RelationshipView, error)
}

type RelationshipRequest struct {
	Revision *int64                      `json:"revision"`
	Action   string                      `json:"action"`
	TargetID string                      `json:"target_id"`
	Setting  relationships.SeriesSetting `json:"setting"`
}

func (a *accountHandlers) cardRelationships(w http.ResponseWriter, r *http.Request) {
	if !a.libraryAccess(w, r) {
		return
	}
	if a.opts.Relationships == nil {
		apiError(w, 503, "relationships_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	version := -(a.opts.Now().Unix()/86400 + 1)
	hidden, err := a.hiddenRelationshipCards(ctx)
	if err != nil {
		relationshipError(w, err)
		return
	}
	if hidden[r.PathValue("id")] {
		relationshipError(w, relationships.ErrMissing)
		return
	}
	view, err := a.opts.Relationships.Relationships(ctx, r.PathValue("id"), version)
	if err != nil {
		relationshipError(w, err)
		return
	}
	if !a.libraryAccess(w, r) {
		return
	}
	replyJSON(w, 200, visibleRelationships(view, hidden))
}

func (a *accountHandlers) changeCardRelationships(w http.ResponseWriter, r *http.Request) {
	var input RelationshipRequest
	if !readJSON(w, r, &input) || !a.libraryAccess(w, r) {
		return
	}
	if input.Revision == nil {
		relationshipError(w, relationships.ErrInvalid)
		return
	}
	change := relationships.RelationshipChange{CardID: r.PathValue("id"), Revision: *input.Revision, Action: input.Action, TargetID: input.TargetID, Setting: input.Setting}
	if !relationships.ValidChange(change) {
		relationshipError(w, relationships.ErrInvalid)
		return
	}
	if a.opts.Relationships == nil {
		apiError(w, 503, "relationships_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	hidden, err := a.hiddenRelationshipCards(ctx)
	if err != nil {
		relationshipError(w, err)
		return
	}
	if hidden[change.CardID] || hidden[change.TargetID] {
		relationshipError(w, relationships.ErrMissing)
		return
	}
	view, err := a.opts.Relationships.ChangeRelationships(ctx, change, -(a.opts.Now().Unix()/86400 + 1))
	if err != nil {
		relationshipError(w, err)
		return
	}
	replyJSON(w, 200, visibleRelationships(view, hidden))
}

func relationshipError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, relationships.ErrInvalid):
		apiError(w, 400, "invalid_card_relationship")
	case errors.Is(err, relationships.ErrConflict):
		apiError(w, 409, "card_relationships_changed")
	case errors.Is(err, relationships.ErrMissing):
		apiError(w, 404, "card_not_available")
	default:
		apiError(w, 503, "relationships_unavailable")
	}
}

func (a *accountHandlers) hiddenRelationshipCards(ctx context.Context) (map[string]bool, error) {
	snapshot, err := a.opts.Library.Current(ctx)
	if err != nil || !snapshot.QuarantineEnabled {
		return nil, err
	}
	hidden := make(map[string]bool, len(snapshot.Held))
	for _, card := range snapshot.Held {
		hidden[card.Gift.ID] = true
	}
	return hidden, nil
}

func visibleRelationships(view relationships.RelationshipView, hidden map[string]bool) relationships.RelationshipView {
	held := func(card relationships.RelatedCard) bool { return hidden[card.ID] }
	view.Versions = slices.DeleteFunc(view.Versions, held)
	view.Suggestions = slices.DeleteFunc(view.Suggestions, held)
	view.Series = slices.DeleteFunc(view.Series, held)
	view.Previous = slices.DeleteFunc(view.Previous, held)
	view.Next = slices.DeleteFunc(view.Next, held)
	return view
}
