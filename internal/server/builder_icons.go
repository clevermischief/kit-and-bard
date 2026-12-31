package server

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"

	"kitandbard/internal/icons"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

// BuilderIconCatalog is the icon picker's catalogue and its web icon check.
type BuilderIconCatalog interface {
	Icons(ctx context.Context) (studio.IconList, error)
	CheckWebIcon(ctx context.Context, raw string, fresh bool) (studio.WebIconCheck, error)
	Numerals(ctx context.Context) ([]string, error) // Yoto's numeral icons, 1 at index 0
}

// BuilderWebIconCheck is what the server found at a web icon's address. Status is
// "ok", "unavailable" or "not_image"; Warnings may hold "not_png_or_gif" and "not_16x16".
// Preview is the image as a data: URL for the parent's preview, "" when there is none; it
// is never kept. Width, Height and Frames are 0 when the size could not be read.
type BuilderWebIconCheck struct {
	Status      string   `json:"status"`
	Format      string   `json:"format"`
	Width       int      `json:"width"`
	Height      int      `json:"height"`
	Frames      int      `json:"frames"`
	Preview     string   `json:"preview"`
	HomeNetwork bool     `json:"home_network"`
	Warnings    []string `json:"warnings"`
	CheckedAt   int64    `json:"checked_at"`
}

// BuilderIconUse is one chapter of the household's own cards that shows an icon.
type BuilderIconUse struct {
	CardID    string `json:"card_id"`
	CardTitle string `json:"card_title"`
	Title     string `json:"title"`
}

// BuilderIconChoice is one static icon the picker offers. Ref is what a chapter carries;
// ImageURL is the image on this server. SameAs lists references with exactly these
// pixels, folded into this entry; Group numbers a variant group from 1, 0 being none.
// Width, Height and Frames are 0 until the image has been read.
type BuilderIconChoice struct {
	Ref      string           `json:"ref"`
	Title    string           `json:"title"`
	Sources  []string         `json:"sources"` // "cards", "yoto", "uploads", "library"
	ImageURL string           `json:"image_url"`
	Count    int              `json:"count"` // chapters of the household's cards that use it
	Uses     []BuilderIconUse `json:"uses"`
	SameAs   []string         `json:"same_as"`
	Group    int              `json:"group"`
	Width    int              `json:"width"`
	Height   int              `json:"height"`
	Frames   int              `json:"frames"`
	AddedAt  int64            `json:"added_at"` // ms: uploaded, or first card in the library to show it; 0 unknown
}

// BuilderIconList is every icon the picker offers, in the order to show them, with when
// each source was last read (0 before the first read) and how many icons' images have been
// read so far.
type BuilderIconList struct {
	Icons         []BuilderIconChoice `json:"icons"`
	YotoReadAt    int64               `json:"yoto_read_at"`
	UploadsReadAt int64               `json:"uploads_read_at"`
	ImagesRead    int                 `json:"images_read"`
	ImagesTotal   int                 `json:"images_total"`
	Indexing      bool                `json:"indexing"`
	IndexedAt     int64               `json:"indexed_at"`
}

// maxIconChoices bounds one answer, like the catalogue each source is kept to.
const maxIconChoices = 10000

func (a *accountHandlers) builderIcons(w http.ResponseWriter, r *http.Request) {
	if !a.builderReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	list, err := a.opts.Builder.Icons(ctx)
	if err != nil {
		builderError(w, err)
		return
	}
	view := BuilderIconList{Icons: make([]BuilderIconChoice, 0, min(len(list.Icons), maxIconChoices)),
		YotoReadAt: readAt(list.Reads[studio.CatalogYoto]), UploadsReadAt: readAt(list.Reads[studio.CatalogUploads]),
		ImagesRead: list.Read, ImagesTotal: list.Total}
	view.Indexing, view.IndexedAt = builderIndexing(a.opts.Builder.IndexState())
	for _, icon := range list.Icons[:min(len(list.Icons), maxIconChoices)] {
		view.Icons = append(view.Icons, a.builderIconChoice(icon))
	}
	replyRevalidatedJSON(w, r, view)
}

func (a *accountHandlers) builderIconChoice(icon icons.Icon) BuilderIconChoice {
	choice := BuilderIconChoice{Ref: icon.Ref, Title: icon.Title, Sources: []string{}, ImageURL: a.artworkURL(yoto.IconImageURL(icon.Ref), ""),
		Count: icon.Count, Uses: make([]BuilderIconUse, 0, len(icon.Uses)), SameAs: append([]string{}, icon.SameAs...),
		Group: icon.Group, Width: icon.Width, Height: icon.Height, Frames: icon.Frames, AddedAt: readAt(icon.AddedAt)}
	for _, s := range []struct {
		flag icons.Source
		name string
	}{{icons.FromCards, "cards"}, {icons.FromYoto, "yoto"}, {icons.FromUploads, "uploads"}, {icons.FromLibrary, "library"}} {
		if icon.Sources&s.flag != 0 {
			choice.Sources = append(choice.Sources, s.name)
		}
	}
	for _, u := range icon.Uses {
		choice.Uses = append(choice.Uses, BuilderIconUse{CardID: u.CardID, CardTitle: u.CardTitle, Title: u.Title})
	}
	return choice
}

// checkBuilderWebIcon fetches a web icon's address with the guarded client, as streams
// are checked. It is a POST, so the request protections stop another site from
// making this server fetch an address.
func (a *accountHandlers) checkBuilderWebIcon(w http.ResponseWriter, r *http.Request) {
	var input BuilderStreamRequest
	if !a.builderReady(w) || !readJSON(w, r, &input) {
		return
	}
	checked, err := a.opts.Builder.CheckWebIcon(r.Context(), input.URL, input.Fresh)
	if err != nil {
		builderError(w, err)
		return
	}
	view := BuilderWebIconCheck{Status: checked.Status, Format: checked.Format, Width: checked.Width, Height: checked.Height,
		Frames: checked.Frames, HomeNetwork: checked.HomeNetwork, Warnings: append([]string{}, checked.Warnings...),
		CheckedAt: checked.CheckedAt.UnixMilli()}
	if len(checked.Preview) > 0 {
		view.Preview = "data:" + checked.Format + ";base64," + base64.StdEncoding.EncodeToString(checked.Preview)
	}
	replyJSON(w, http.StatusOK, view)
}

func readAt(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// replyRevalidatedJSON answers 200 with an ETag, or 304 when the browser already holds
// this answer: the icon list is large and rarely changes between openings of the picker.
func replyRevalidatedJSON(w http.ResponseWriter, r *http.Request, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		apiError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Add("Vary", "Accept-Encoding")
	body = append(body, '\n')
	// The list is about 200 KB of text that gzips to a sixth; it carries no secrets.
	if acceptsGzip(r.Header.Get("Accept-Encoding")) {
		if compressed, err := gzip.NewWriterLevel(w, gzip.BestSpeed); err == nil {
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(http.StatusOK)
			_, _ = compressed.Write(body)
			_ = compressed.Close()
			return
		}
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
