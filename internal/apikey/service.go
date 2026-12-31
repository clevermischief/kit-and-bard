package apikey

import (
	"context"
	"crypto/hmac"
	"errors"
	"io"
	"kitandbard/internal/yoto"
	"slices"
	"time"
)

// Store is the Players store: the parent's records and the link's use of them.
type Store interface {
	RecordStore
	UseStore
}

// RecordStore keeps the keys a parent edits.
type RecordStore interface {
	Keys(ctx context.Context) ([]Key, error)
	CreateKey(ctx context.Context, j Key, key StoredSecret) (Key, error)
	UpdateKey(ctx context.Context, j Key) (Key, error)
	RotateKey(ctx context.Context, id int64, key StoredSecret) (Key, error)
	DeleteKey(ctx context.Context, id int64) error
}

// UseStore finds a key by its secret and notes when and from where it was used.
type UseStore interface {
	KeyBySecret(ctx context.Context, hash string) (Key, error)
	KeyByID(ctx context.Context, id int64) (Key, error)
	// TouchKey sets the last-used time and address: at most once a minute, or at once
	// when the address changes.
	TouchKey(ctx context.Context, id, at int64, ip string) error
}

// Lookup answers whether an ID exists now; the service builds one per save.
type Lookup func(ctx context.Context) (func(string) bool, error)

type Options struct {
	Store   Store
	Players Lookup // known players, hidden ones included
	Cards   Lookup // cards in the household library
	Random  io.Reader
	Now     func() time.Time
	Sealer  Sealer // keeps link secrets so Settings can show the address again
}

// Sealer encrypts link secrets with the master key.
type Sealer interface {
	Seal(secret string) (string, error)
	Open(sealed string) (string, error)
}

type Service struct{ opts Options }

func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Players == nil || opts.Cards == nil || opts.Random == nil || opts.Now == nil || opts.Sealer == nil {
		return nil, errors.New("API keys need a store, the players, the library, randomness, a clock and a sealer")
	}
	return &Service{opts: opts}, nil
}

// List is every key with its secret, for the parent's Settings.
func (s *Service) List(ctx context.Context) ([]Key, error) {
	list, err := s.opts.Store.Keys(ctx)
	for i := range list {
		list[i] = s.revealed(list[i])
	}
	return list, err
}

// revealed opens the kept secret. A secret that cannot be opened (a replaced master key)
// is left empty, and a new key fixes it.
func (s *Service) revealed(j Key) Key {
	if j.SecretSealed != "" {
		j.Secret, _ = s.opts.Sealer.Open(j.SecretSealed)
	}
	return j
}

// newKey draws a link secret and what the store keeps of it.
func (s *Service) newKey() (string, StoredSecret, error) {
	secret, err := newSecret(s.opts.Random)
	if err != nil {
		return "", StoredSecret{}, err
	}
	sealed, err := s.opts.Sealer.Seal(secret)
	if err != nil {
		return "", StoredSecret{}, err
	}
	return secret, StoredSecret{Hash: hashSecret(secret), Sealed: sealed}, nil
}

// Create saves a new key and returns its secret.
func (s *Service) Create(ctx context.Context, j Key) (Key, string, error) {
	clean, err := s.checked(ctx, j, nil)
	if err != nil {
		return Key{}, "", err
	}
	secret, key, err := s.newKey()
	if err != nil {
		return Key{}, "", err
	}
	clean.CreatedAt = s.opts.Now().UnixMilli()
	saved, err := s.opts.Store.CreateKey(ctx, clean, key)
	if err != nil {
		return Key{}, "", err
	}
	saved.Secret = secret
	return saved, secret, nil
}

func (s *Service) Update(ctx context.Context, j Key) (Key, error) {
	if j.ID <= 0 || j.Revision <= 0 {
		return Key{}, ErrInvalid
	}
	// A retained local reference from earlier versions may contain a dash or underscore.
	// Keep it through an unrelated edit without admitting a new provider card with that ID.
	var retained []string
	if slices.ContainsFunc(j.Cards, func(id string) bool { return !yoto.ValidCardID(id) }) {
		old, err := s.opts.Store.KeyByID(ctx, j.ID)
		if err != nil {
			return Key{}, err
		}
		retained = old.Cards
	}
	clean, err := s.checked(ctx, j, retained)
	if err != nil {
		return Key{}, err
	}
	saved, err := s.opts.Store.UpdateKey(ctx, clean)
	return s.revealed(saved), err
}

// Rotate gives the key a new secret; the old one stops working at once.
func (s *Service) Rotate(ctx context.Context, id int64) (Key, string, error) {
	if id <= 0 {
		return Key{}, "", ErrNotFound
	}
	secret, key, err := s.newKey()
	if err != nil {
		return Key{}, "", err
	}
	saved, err := s.opts.Store.RotateKey(ctx, id, key)
	if err != nil {
		return Key{}, "", err
	}
	saved.Secret = secret
	return saved, secret, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrNotFound
	}
	return s.opts.Store.DeleteKey(ctx, id)
}

// Authenticate finds the key a secret belongs to, read fresh on every request so a change
// or revocation applies at once, and notes the client's address. Any unknown or malformed
// secret is ErrNotFound; a key past its expiry is ErrExpired.
func (s *Service) Authenticate(ctx context.Context, secret, ip string) (Key, error) {
	if !ValidSecret(secret) {
		return Key{}, ErrNotFound
	}
	j, err := s.opts.Store.KeyBySecret(ctx, hashSecret(secret))
	if err != nil {
		return Key{}, err
	}
	now := s.opts.Now().UnixMilli()
	if j.Expired(now) {
		return Key{}, ErrExpired
	}
	if len(ip) > 45 {
		ip = ip[:45]
	}
	if now-j.LastUsedAt >= time.Minute.Milliseconds() || ip != j.LastUsedIP {
		if err := s.opts.Store.TouchKey(ctx, j.ID, now, ip); err != nil {
			return Key{}, err
		}
		j.LastUsedAt, j.LastUsedIP = now, ip
	}
	return j, nil
}

// ArtAccess finds the key a cover address's pass belongs to (ArtPass). It does not
// count as using the key. Any unknown or wrong pass is ErrNotFound.
func (s *Service) ArtAccess(ctx context.Context, pass string) (Key, error) {
	id, signature, ok := parseArtPass(pass)
	if !ok {
		return Key{}, ErrNotFound
	}
	j, err := s.opts.Store.KeyByID(ctx, id)
	if err != nil {
		return Key{}, err
	}
	if !hmac.Equal([]byte(signature), []byte(artSignature(j.SecretHash))) {
		return Key{}, ErrNotFound
	}
	return j, nil
}

// checked cleans a key and requires its listed players to be known and its listed
// cards to be in the library.
func (s *Service) checked(ctx context.Context, j Key, retained []string) (Key, error) {
	legacy := func(id string) bool { return !yoto.ValidCardID(id) && slices.Contains(retained, id) }
	clean, err := j.clean(retained...)
	if err != nil {
		return Key{}, err
	}
	if len(clean.Players) > 0 {
		known, err := s.opts.Players(ctx)
		if err != nil {
			return Key{}, err
		}
		if slices.ContainsFunc(clean.Players, func(id string) bool { return !known(id) }) {
			return Key{}, ErrInvalid
		}
	}
	if len(clean.Cards) > 0 {
		inLibrary, err := s.opts.Cards(ctx)
		if err != nil {
			return Key{}, err
		}
		if slices.ContainsFunc(clean.Cards, func(id string) bool { return !legacy(id) && !inLibrary(id) }) {
			return Key{}, ErrCard
		}
	}
	return clean, nil
}
