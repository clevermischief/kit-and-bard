package main

import (
	"context"
	"kitandbard/internal/commandlog"

	"kitandbard/internal/apikey"
	"kitandbard/internal/auth"
	"kitandbard/internal/battery"
	"kitandbard/internal/bookmarks"
	"kitandbard/internal/cards"
	"kitandbard/internal/diagnostics"
	"kitandbard/internal/history"
	"kitandbard/internal/instanceexport"
	"kitandbard/internal/library"
	"kitandbard/internal/listeners"
	"kitandbard/internal/listening"
	"kitandbard/internal/notify"
	"kitandbard/internal/players"
	"kitandbard/internal/routinerun"
	"kitandbard/internal/server"
	"kitandbard/internal/storage"
	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

// Only the composition root receives the storage lifecycle manager. Feature
// constructors receive their consumer-owned contracts over the selected layout.
type accountStores struct {
	users        auth.Users
	sessions     auth.Sessions
	sessionAdmin auth.SessionAdmin
	vault        vault.Repository // the Players grant
	studioVault  vault.Repository // the Studio grant
	check        func(context.Context) error
	schemas      func(context.Context) (string, []server.SupportSchemaVersion, error)
	exports      instanceexport.Source
	existingKey  bool
}

type libraryMetadata interface {
	LoadLibraryContents(context.Context, int64) (library.ContentIndex, error)
	CachedCardDetail(context.Context, string, int64) (yoto.CardDetail, bool, error)
	SaveCardDetail(context.Context, string, int64, yoto.CardDetail) error
}

type libraryStores struct {
	photos        server.CardPhotoStore
	cards         library.Repository
	quarantine    library.QuarantineStore
	embargo       library.EmbargoStore
	annotations   library.AnnotationStore
	metadata      libraryMetadata
	relationships server.RelationshipSource
}

// Preserve optional contracts explicitly: narrowing to HistorySource alone
// would hide reports, and narrowing retention could lose atomic context expiry.
type historyReader interface {
	server.HistorySource
	server.HistoryReportSource
}

type retentionStore interface {
	history.RetentionStore
	history.RetentionApplier
}

type playerStores struct {
	players     players.Repository
	titles      cards.Repository
	history     history.Repository
	retention   retentionStore
	historyRead historyReader
	positions   bookmarks.Repository
	bookmarks   server.BookmarkSource
	shortcuts   server.ShortcutSource
	battery     battery.Repository
	batteryRead server.BatterySource
	diagnostics diagnostics.Repository
	alerts      notify.Repository
	routines    routineStore
	listeners   listeners.Store
	heard       listeners.HeardStore
	keys        apikey.Store
	commands    commandlog.Store
	totals      listening.Store
	chapters    func(context.Context, []string) (map[string][]listening.Chapter, error)
	totalTitles func(context.Context, []string) (map[string]string, error)
}

// routineStore is the routine storage of the runner and of the dashboard.
type routineStore interface {
	routinerun.Store
	routinerun.Definitions
	routinerun.RunLog
}

func bindAccountStores(store *storage.Runtime) accountStores {
	schemas := func(ctx context.Context) (string, []server.SupportSchemaVersion, error) {
		layout, raw, err := store.SchemaVersions(ctx)
		if err != nil {
			return layout, nil, err
		}
		out := make([]server.SupportSchemaVersion, len(raw))
		for i, item := range raw {
			out[i] = server.SupportSchemaVersion{Store: item.Store, Version: item.Version}
		}
		return layout, out, nil
	}
	return accountStores{users: store.Foundation, sessions: store.Foundation, sessionAdmin: store.Foundation,
		vault: store.Account, studioVault: store.Account.Grant(storage.GrantStudio), check: store.Check, schemas: schemas, exports: store.Exports(), existingKey: store.RequiresExistingKey()}
}

func bindLibraryStores(store *storage.Runtime) libraryStores {
	metadata := store.PlayerLibrary()
	return libraryStores{photos: store.Library, cards: metadata, quarantine: store.Library, embargo: store.Library, annotations: store.Library, metadata: metadata, relationships: store.Library}
}

func bindPlayerStores(store *storage.Runtime) playerStores {
	players := store.Players
	metadata := store.Library.LibraryReportMetadata()
	reports := players.PlayerReports(metadata)
	cards := players.PlayerCards(store.Library.LibraryAdmission())
	return playerStores{players: players, titles: players, history: players, retention: players, historyRead: reports,
		positions: cards, bookmarks: cards, shortcuts: cards, battery: players, batteryRead: reports, diagnostics: players, alerts: players, routines: players, listeners: players, heard: players, keys: players, commands: players,
		totals: players, chapters: metadata.ListeningChapters, totalTitles: reports.ListeningTitles}
}
