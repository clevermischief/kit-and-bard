package server

import (
	"log/slog"
	"slices"
	"strconv"

	"kitandbard/internal/services"
)

// ServiceConnection is one connected service as the dashboard sees it: never its
// key, and of its address only the host. LastStatus is "ok" or a short reason code.
type ServiceConnection struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Host       string   `json:"host"`
	Features   []string `json:"features"`
	HasKey     bool     `json:"has_key"`
	LastStatus string   `json:"last_status"`
	LastAt     int64    `json:"last_at"`
	LastOKAt   int64    `json:"last_ok_at"`
	// Copies says the service lets this key copy titles' audio onto cards; Reports that
	// it takes listening reports from this key.
	Copies  bool `json:"copies"`
	Reports bool `json:"reports"`
}

// ServiceList is every connected service and how many there may be.
type ServiceList struct {
	Services []ServiceConnection `json:"services"`
	Max      int                 `json:"max"`
}

// ServiceInput connects a service. The key is taken once and never answered back.
type ServiceInput struct {
	Address string `json:"address"`
	Key     string `json:"key"`
	Name    string `json:"name"`
}

func (ServiceInput) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// ServiceSource is where a service's titles come from, named as the service names it.
// IconURL reads its picture through this server, or is empty.
type ServiceSource struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kinds   []string `json:"kinds"`
	IconURL string   `json:"icon_url"`
}

// ServiceSources is a service's sources.
type ServiceSources struct {
	Sources []ServiceSource `json:"sources"`
}

// ServiceListener is a person a title can play for.
type ServiceListener struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// ServiceItem is one title of a connected service. CoverURL reads its cover through this
// server, or is empty. Seconds is 0 when the service gave no length, and AddedAt, in Unix
// milliseconds, is 0 when it did not say when the household added the title.
type ServiceItem struct {
	ID          string            `json:"id"`
	Source      string            `json:"source"`
	Kind        string            `json:"kind"`
	Title       string            `json:"title"`
	Authors     []string          `json:"authors"`
	Narrators   []string          `json:"narrators"`
	AddedAt     int64             `json:"added_at"`
	Series      string            `json:"series"`
	Seconds     int               `json:"seconds"`
	Approximate bool              `json:"approximate"`
	Available   bool              `json:"available"`
	Reason      string            `json:"reason"`
	CoverURL    string            `json:"cover_url"`
	Listeners   []ServiceListener `json:"listeners"`
	Layouts     []string          `json:"layouts"`
	Parts       int               `json:"parts"`
	Files       bool              `json:"files"` // its audio may be copied onto a card
}

// ServiceItems is the titles read from a service. Truncated says the service has more than
// Max, the most this server reads.
type ServiceItems struct {
	Items     []ServiceItem `json:"items"`
	Truncated bool          `json:"truncated"`
	Max       int           `json:"max"`
}

// ServiceItemPart is one chapter or track of a title, counted from 1.
type ServiceItemPart struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Seconds int    `json:"seconds"`
}

// ServiceItemDetail is one title with its description and parts.
type ServiceItemDetail struct {
	Item        ServiceItem       `json:"item"`
	Description string            `json:"description"`
	Parts       []ServiceItemPart `json:"parts"`
}

// ServiceStreamsRequest asks for a title's address: for one listener, or with none for
// whoever's player it is; and one layout, or none for one address for the whole title.
type ServiceStreamsRequest struct {
	Listener string `json:"listener"`
	Layout   string `json:"layout"`
}

// ServiceStream is one address for a stream chapter or track. Format is "mp3", "aac" or
// empty, which leaves it to the stream check. The address may be a secret: it is answered
// here for the draft and never logged.
type ServiceStream struct {
	Title  string `json:"title"`
	URL    string `json:"url"`
	Format string `json:"format"`
}

func (ServiceStream) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// ServiceStreams is the address or addresses a service made for a title.
type ServiceStreams struct {
	Streams []ServiceStream `json:"streams"`
}

func (ServiceStreams) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

func serviceConnectionView(c services.Connection) ServiceConnection {
	return ServiceConnection{ID: c.ID, Name: c.Name, Host: c.Host, Features: c.Features, HasKey: c.HasKey,
		LastStatus: c.LastStatus, LastAt: c.LastAt, LastOKAt: c.LastOKAt,
		Copies:  slices.Contains(c.Features, services.FeatureFiles) && slices.Contains(c.Grants, services.FeatureFiles),
		Reports: c.Reports && slices.Contains(c.Grants, services.GrantListening)}
}

func servicePath(id int64) string { return "/api/v1/services/" + strconv.FormatInt(id, 10) }

func serviceSourceView(id int64, s services.Source) ServiceSource {
	out := ServiceSource{ID: s.ID, Name: s.Name, Kinds: s.Kinds}
	if s.Icon {
		out.IconURL = servicePath(id) + "/sources/" + s.ID + "/icon"
	}
	return out
}

// serviceItemView is a title for the browser. Its ids were checked against the contract's
// characters, so they go into this server's addresses as they are.
func serviceItemView(id int64, item services.Item) ServiceItem {
	out := ServiceItem{ID: item.ID, Source: item.Source, Kind: item.Kind, Title: item.Title, Authors: item.Authors, Narrators: item.Narrators,
		AddedAt: item.AddedAt, Series: item.Series, Seconds: item.Seconds, Approximate: item.Approximate, Available: item.Available, Reason: item.Reason,
		Listeners: make([]ServiceListener, 0, len(item.Listeners)), Layouts: item.Layouts, Parts: item.PartsCount, Files: item.Files && item.Available}
	if item.Cover {
		out.CoverURL = servicePath(id) + "/items/" + item.ID + "/cover"
	}
	for _, l := range item.Listeners {
		out.Listeners = append(out.Listeners, ServiceListener{ID: l.ID, Label: l.Label})
	}
	return out
}

func serviceItemDetailView(id int64, item services.Item) ServiceItemDetail {
	out := ServiceItemDetail{Item: serviceItemView(id, item), Description: item.Description, Parts: make([]ServiceItemPart, 0, len(item.Parts))}
	for _, p := range item.Parts {
		out.Parts = append(out.Parts, ServiceItemPart{Number: p.Number, Title: p.Title, Seconds: p.Seconds})
	}
	return out
}
