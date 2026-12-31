package listeners

import (
	"context"
	"errors"
	"slices"
)

// Store is the Players store.
type Store interface {
	ListenerOverview(ctx context.Context) (Overview, error)
	CreateListener(ctx context.Context, p Listener) (Listener, error)
	UpdateListener(ctx context.Context, p Listener) (Listener, error)
	DeleteListener(ctx context.Context, id int64) error
	SaveListenerCard(ctx context.Context, c ListenerCard) (ListenerCard, error)
}

// Lookup answers whether an ID exists now; the service builds one per save.
type Lookup func(ctx context.Context) (func(string) bool, error)

type Options struct {
	Store   Store
	Cards   Lookup     // cards in the household library, archived ones included
	Players Lookup     // known players, hidden ones included
	Heard   HeardStore // who listened to history entries; optional
}

type Service struct{ opts Options }

func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Cards == nil || opts.Players == nil {
		return nil, errors.New("listeners need a store, the library and the players")
	}
	return &Service{opts: opts}, nil
}

func (s *Service) Overview(ctx context.Context) (Overview, error) {
	return s.opts.Store.ListenerOverview(ctx)
}

func (s *Service) Create(ctx context.Context, p Listener) (Listener, error) {
	clean, err := s.profile(ctx, p)
	if err != nil {
		return Listener{}, err
	}
	return s.opts.Store.CreateListener(ctx, clean)
}

func (s *Service) Update(ctx context.Context, p Listener) (Listener, error) {
	if p.ID <= 0 || p.Revision <= 0 {
		return Listener{}, ErrInvalid
	}
	clean, err := s.profile(ctx, p)
	if err != nil {
		return Listener{}, err
	}
	return s.opts.Store.UpdateListener(ctx, clean)
}

// Delete removes the profile and only its favourites; ratings and other profiles stay.
func (s *Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrNotFound
	}
	return s.opts.Store.DeleteListener(ctx, id)
}

func (s *Service) profile(ctx context.Context, p Listener) (Listener, error) {
	clean, err := p.clean()
	if err != nil {
		return Listener{}, err
	}
	known, err := s.opts.Players(ctx)
	if err != nil {
		return Listener{}, err
	}
	if slices.ContainsFunc(clean.Players, func(id string) bool { return !known(id) }) {
		return Listener{}, ErrInvalid
	}
	return clean, nil
}

// SaveCard replaces a card's listener favourites and its star rating together. The card
// must be in the household library; the listeners must exist.
func (s *Service) SaveCard(ctx context.Context, c ListenerCard) (ListenerCard, error) {
	clean, err := c.clean()
	if err != nil {
		return ListenerCard{}, err
	}
	inLibrary, err := s.opts.Cards(ctx)
	if err != nil {
		return ListenerCard{}, err
	}
	if !inLibrary(clean.CardID) {
		return ListenerCard{}, ErrCard
	}
	overview, err := s.opts.Store.ListenerOverview(ctx)
	if err != nil {
		return ListenerCard{}, err
	}
	for _, id := range clean.Listeners {
		if !slices.ContainsFunc(overview.Listeners, func(p Listener) bool { return p.ID == id }) {
			return ListenerCard{}, ErrInvalid
		}
	}
	return s.opts.Store.SaveListenerCard(ctx, clean)
}
