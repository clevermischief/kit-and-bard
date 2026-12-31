package services

import (
	"context"
	"crypto/cipher"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"time"
)

// listTimeout bounds reading a whole list of titles, however many answers it takes.
const listTimeout = 45 * time.Second

// Repository stores connections. The sealed address and key are kept as given; storage
// never opens them. CreateConnectedService answers ErrTooMany once MaxConnections exist.
type Repository interface {
	ConnectedServices(ctx context.Context) ([]Stored, error)
	ConnectedService(ctx context.Context, id int64) (Stored, error)
	CreateConnectedService(ctx context.Context, row Stored) (int64, error)
	DeleteConnectedService(ctx context.Context, id int64) error
	RecordServiceCheck(ctx context.Context, id int64, check Check) error
}

// Check is what asking a connection's service what it is came to.
type Check struct {
	Status   string   // StatusOK or a Fail code
	At       int64    // Unix milliseconds
	Features []string // what the catalog offers now; kept only with StatusOK
	Grants   []string // what the key may do now; kept only with StatusOK
	Reports  bool     // whether the service takes listening reports; kept only with StatusOK
}

// Options wires storage, the outbound client made by NewClient, the master-key cipher and
// the clock.
type Options struct {
	Repository Repository
	Client     *http.Client
	Key        cipher.AEAD
	Random     io.Reader
	Now        func() time.Time
	Logger     *slog.Logger
}

func (Options) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// Service keeps the connections and calls their catalogs. It holds no state of its own.
type Service struct {
	store   Repository
	catalog catalog
	files   catalog // the same client with time to read a large piece
	sealer  sealer
	now     func() time.Time
	logger  *slog.Logger
}

func New(opts Options) (*Service, error) {
	if opts.Repository == nil || opts.Client == nil || opts.Key == nil || opts.Random == nil || opts.Now == nil || opts.Logger == nil {
		return nil, errors.New("connected services need storage, a client, a key, randomness, a clock and a logger")
	}
	files := *opts.Client
	files.Timeout = fileTimeout
	return &Service{store: opts.Repository, catalog: catalog{caller{http: opts.Client}}, files: catalog{caller{http: &files}},
		sealer: sealer{key: opts.Key, random: opts.Random}, now: opts.Now, logger: opts.Logger}, nil
}

// Connections lists every connection without its key or its full address.
func (s *Service) Connections(ctx context.Context) ([]Connection, error) {
	rows, err := s.store.ConnectedServices(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Connection, 0, len(rows))
	for _, row := range rows {
		out = append(out, s.public(row))
	}
	return out, nil
}

func (s *Service) public(row Stored) Connection {
	connection := row.Connection
	_, err := s.sealer.open(row.Sealed)
	connection.HasKey = err == nil
	if connection.Features == nil {
		connection.Features = []string{}
	}
	if connection.Grants == nil {
		connection.Grants = []string{}
	}
	return connection
}

// Connect asks the address what it is, with the key, and saves the connection only when it
// answers as a media-connection, version 1, with a media-catalog, major 1. The name is the
// parent's, or the service's own when the parent gave none.
func (s *Service) Connect(ctx context.Context, in Input) (Connection, error) {
	at, err := in.validate()
	if err != nil {
		return Connection{}, err
	}
	rows, err := s.store.ConnectedServices(ctx)
	if err != nil {
		return Connection{}, err
	}
	if len(rows) >= MaxConnections {
		return Connection{}, ErrTooMany
	}
	found, err := s.catalog.connection(ctx, target{base: at, key: in.Key})
	if err != nil {
		return Connection{}, s.note(0, "connect", err)
	}
	sealed, err := s.sealer.seal(secret{Base: at.String(), Key: in.Key})
	if err != nil {
		return Connection{}, err
	}
	now := s.now().UnixMilli()
	row := Stored{Connection: Connection{Name: connectionName(in.Name, found.Name, at.host), Host: at.host, Features: found.Features,
		Grants: found.Grants, Reports: found.Reports, LastStatus: StatusOK, LastAt: now, LastOKAt: now}, Sealed: sealed}
	if row.ID, err = s.store.CreateConnectedService(ctx, row); err != nil {
		return Connection{}, err
	}
	return s.public(row), nil
}

// connectionName is the parent's name for a service, else the service's own, else its host.
func connectionName(given, own, host string) string {
	for _, name := range []string{given, own} {
		if name = clip(name, maxName); name != "" {
			return name
		}
	}
	return clip(host, maxName)
}

// Check asks the service what it is again and records the result: when it last worked, or
// a short reason when it did not.
func (s *Service) Check(ctx context.Context, id int64) (Connection, error) {
	row, err := s.store.ConnectedService(ctx, id)
	if err != nil {
		return Connection{}, err
	}
	check := Check{Status: StatusOK}
	t, err := s.sealer.open(row.Sealed)
	if err == nil {
		var found offer
		found, err = s.catalog.connection(ctx, t)
		check.Features, check.Grants, check.Reports = found.Features, found.Grants, found.Reports
	}
	if err != nil {
		check.Status = failureCode(s.note(id, "check", err))
	}
	check.At = s.now().UnixMilli()
	if err := s.store.RecordServiceCheck(ctx, id, check); err != nil {
		return Connection{}, err
	}
	if row, err = s.store.ConnectedService(ctx, id); err != nil {
		return Connection{}, err
	}
	return s.public(row), nil
}

// Remove forgets a connection and its key. Addresses the service already made keep
// playing: only the service can end one.
func (s *Service) Remove(ctx context.Context, id int64) error {
	return s.store.DeleteConnectedService(ctx, id)
}

// Sources lists where a service's titles come from.
func (s *Service) Sources(ctx context.Context, id int64) ([]Source, error) {
	t, err := s.target(ctx, id)
	if err != nil {
		return nil, err
	}
	sources, err := s.catalog.sources(ctx, t)
	return sources, s.note(id, "sources", err)
}

// Items lists a service's titles, all of them or one source's or kind's.
func (s *Service) Items(ctx context.Context, id int64, filter ItemFilter) (ItemList, error) {
	if (filter.Source != "" && !validID(filter.Source)) || (filter.Kind != "" && !slices.Contains(Kinds(), filter.Kind)) {
		return ItemList{}, ErrInvalid
	}
	t, err := s.target(ctx, id)
	if err != nil {
		return ItemList{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	list, err := s.catalog.items(ctx, t, filter)
	return list, s.note(id, "items", err)
}

// Item reads one title with its description and parts.
func (s *Service) Item(ctx context.Context, id int64, item string) (Item, error) {
	t, err := s.itemTarget(ctx, id, item)
	if err != nil {
		return Item{}, err
	}
	found, err := s.catalog.item(ctx, t, item)
	return found, s.note(id, "item", err)
}

// Cover reads a title's cover.
func (s *Service) Cover(ctx context.Context, id int64, item string) (Image, error) {
	t, err := s.itemTarget(ctx, id, item)
	if err != nil {
		return Image{}, err
	}
	image, err := s.catalog.picture(ctx, t, "items", item, "cover")
	return image, s.note(id, "cover", err)
}

// SourceIcon reads a source's icon.
func (s *Service) SourceIcon(ctx context.Context, id int64, source string) (Image, error) {
	t, err := s.itemTarget(ctx, id, source)
	if err != nil {
		return Image{}, err
	}
	image, err := s.catalog.picture(ctx, t, "sources", source, "icon")
	return image, s.note(id, "icon", err)
}

// Streams asks a service for the address or addresses of a title, for one listener or for
// whoever's player it is. The addresses go to the caller and nowhere else.
func (s *Service) Streams(ctx context.Context, id int64, item string, req StreamRequest) (Streams, error) {
	if (req.Listener != "" && !validID(req.Listener)) || (req.Layout != "" && !validLayout(req.Layout)) {
		return nil, ErrInvalid
	}
	t, err := s.itemTarget(ctx, id, item)
	if err != nil {
		return nil, err
	}
	streams, err := s.catalog.streams(ctx, t, item, req)
	return streams, s.note(id, "streams", err)
}

// target opens where a connection's calls go.
func (s *Service) target(ctx context.Context, id int64) (target, error) {
	row, err := s.store.ConnectedService(ctx, id)
	if err != nil {
		return target{}, err
	}
	return s.sealer.open(row.Sealed)
}

// itemTarget is target for a call that names a title or a source by its id.
func (s *Service) itemTarget(ctx context.Context, id int64, name string) (target, error) {
	if !validID(name) {
		return target{}, ErrInvalid
	}
	return s.target(ctx, id)
}

// note logs why a call to a service failed, by its code alone: never an address, a key, a
// stream or the service's own words. A title or picture that is not there is not news.
func (s *Service) note(id int64, what string, err error) error {
	var failure Failure
	if errors.As(err, &failure) && failure.Code != FailNotFound && failure.Code != FailPreparing {
		s.logger.Warn("connected service call failed", "connection", id, "call", what, "reason", failure.Code)
	}
	return err
}

// failureCode is the code of a failed call.
func failureCode(err error) string {
	var failure Failure
	if errors.As(err, &failure) {
		return failure.Code
	}
	return FailAnswer
}
