package server

import (
	"math"

	"kitandbard/internal/builder"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

// BuilderLimits are the card limits the page checks files against before uploading.
type BuilderLimits struct {
	Tracks       int   `json:"tracks"`
	TrackSeconds int   `json:"track_seconds"`
	CardSeconds  int   `json:"card_seconds"`
	UploadBytes  int64 `json:"upload_bytes"`
	CardBytes    int64 `json:"card_bytes"`
	TitleMax     int   `json:"title_max"`
	LabelMax     int   `json:"label_max"`
	MaxItems     int   `json:"max_items"`
}

// BuilderDraftSummary is one row of the draft list.
type BuilderDraftSummary struct {
	ID        int64  `json:"id"`
	Revision  int64  `json:"revision"`
	UpdatedAt int64  `json:"updated_at"`
	Title     string `json:"title"`
	Items     int    `json:"items"`
	Cards     int    `json:"cards"`
	Editing   bool   `json:"editing"` // the draft edits a published card
	// CoverImage is the draft's cover on this server, "" when none is chosen yet.
	CoverImage string `json:"cover_image"`
	// Waiting and Failed count the files with no audio yet: still on their way, or given up
	// on. Ready says nothing is left to fix, counting the files that have finished here.
	Waiting int  `json:"waiting"`
	Failed  int  `json:"failed"`
	Ready   bool `json:"ready"`
	// AutoAdd says the server adds the card once it is ready; AddFailed is why it could not,
	// or "".
	AutoAdd   bool   `json:"auto_add"`
	AddFailed string `json:"add_failed"`
}

// BuilderAdded is a draft whose cards the server added to the account by itself.
type BuilderAdded struct {
	LibrarySyncFailed bool     `json:"library_sync_failed,omitempty"`
	Draft             int64    `json:"draft"`
	Titles            []string `json:"titles"`
	At                int64    `json:"at"`
}

// BuilderDraftList is the draft list with the limits the page works with.
type BuilderDraftList struct {
	Drafts []BuilderDraftSummary `json:"drafts"`
	Limits BuilderLimits         `json:"limits"`
	// Numerals are Yoto's numeral icons, chapter n's at n-1; an entry is empty where
	// Yoto has no icon for that number. A chapter with no icon of its own shows its numeral.
	Numerals []BuilderIcon `json:"numerals"`
	// Added are the cards the server added by itself in the last day, newest first.
	Added []BuilderAdded `json:"added"`
	// Fitting says the server can cut, convert and speed up a file kept in Studio files, so a
	// file too long or too big for one track need not be refused.
	Fitting bool `json:"fitting"`
	// Fetching says the server can fetch a file from a web address into Studio files, for a
	// site the browser may not read.
	Fetching bool `json:"fetching"`
}

// BuilderDraftInput creates (revision 0) or replaces a draft.
type BuilderDraftInput struct {
	Revision int64         `json:"revision"`
	Draft    builder.Draft `json:"draft"`
}

// BuilderPart is one card the draft will make.
type BuilderPart struct {
	Number  int    `json:"number"`
	Of      int    `json:"of"`
	Title   string `json:"title"`
	Items   int    `json:"items"`
	Seconds int    `json:"seconds"`
	CardID  string `json:"card_id"` // made before; making again replaces it
}

// BuilderDraftView is a draft with its plan, every problem that stops it being made and
// the image for each icon its chapters carry.
type BuilderDraftView struct {
	ID        int64             `json:"id"`
	Revision  int64             `json:"revision"`
	UpdatedAt int64             `json:"updated_at"`
	Draft     builder.Draft     `json:"draft"`
	Plan      []BuilderPart     `json:"plan"`
	Problems  []builder.Problem `json:"problems"`
	Icons     []BuilderIcon     `json:"icons"`
	EditCard  string            `json:"edit_card_id"` // the published card this draft edits, or ""
	// CoverImage shows the draft's own cover, "" for a ready-made one or none.
	CoverImage string `json:"cover_image"`
	// CardCover is the kept cover the edited card has now, so it can be changed, or "".
	CardCover string `json:"card_cover"`
	// AddFailed is why the server could not add the card by itself, or "".
	AddFailed string `json:"add_failed"`
}

// BuilderIcon is the image on this server for one "yoto:#" icon reference.
type BuilderIcon struct {
	Icon string `json:"icon"`
	URL  string `json:"url"`
}

// BuilderRevisionRequest names the draft revision a publish acts on.
type BuilderRevisionRequest struct {
	Revision int64 `json:"revision"`
}

// BuilderPublished lists the cards made or replaced on Yoto.
type BuilderPublished struct {
	LibrarySyncFailed bool             `json:"library_sync_failed,omitempty"`
	Draft             BuilderDraftView `json:"draft"`
	Cards             []BuilderPart    `json:"cards"`
	Finished          bool             `json:"finished"` // every card is in the account and the draft is gone
}

// BuilderError carries the draft's problems when it cannot be made.
type BuilderError struct {
	Error    string            `json:"error"`
	Problems []builder.Problem `json:"problems"`
}

// BuilderUploadSlot is where the browser PUTs one file, with only a Content-Type header.
// The URL is presigned and is never logged.
type BuilderUploadSlot struct {
	UploadID  string `json:"upload_id"`
	UploadURL string `json:"upload_url"`
}

// BuilderSentRequest tells the server the browser's upload has finished.
type BuilderSentRequest struct {
	Filename string `json:"filename"`
	Loudnorm bool   `json:"loudnorm"`
}

// BuilderUpload is one upload's state: transcoding, ready (with the reference) or failed.
type BuilderUpload struct {
	ID    string            `json:"id"`
	Title string            `json:"title"` // from the file name; "" asks the parent for one
	State string            `json:"state"`
	Audio *builder.AudioRef `json:"audio"`
	Error string            `json:"error"`
}

// BuilderAudio is one reusable audio reference.
type BuilderAudio struct {
	Audio      builder.AudioRef `json:"audio"`
	Title      string           `json:"title"`
	Source     string           `json:"source"`
	SourceCard string           `json:"source_card_id"`
	AddedAt    int64            `json:"added_at"`
}

// BuilderIndexState says whether the household's own cards are being read.
type BuilderIndexState struct {
	Indexing  bool  `json:"indexing"`
	IndexedAt int64 `json:"indexed_at"` // 0 before the first read
}

// BuilderStreamRequest asks for a stream address to be checked.
type BuilderStreamRequest struct {
	URL   string `json:"url"`
	Fresh bool   `json:"fresh"`
}

// BuilderStreamCheck is a checked stream. ListenURL is what the parent's own device
// plays to listen; it is the stream after any playlist.
type BuilderStreamCheck struct {
	Status      string `json:"status"`
	Reason      string `json:"reason"`
	Format      string `json:"format"`
	HTTPStatus  int    `json:"http_status"`
	Playlist    bool   `json:"playlist"`
	HomeNetwork bool   `json:"home_network"`
	ListenURL   string `json:"listen_url"`
	Inline      bool   `json:"inline"`
	CheckedAt   int64  `json:"checked_at"`
}

func builderLimits(lim builder.Limits) BuilderLimits {
	return BuilderLimits{Tracks: lim.Tracks, TrackSeconds: int(lim.TrackSeconds), CardSeconds: int(lim.CardSeconds),
		UploadBytes: lim.UploadBytes, CardBytes: lim.CardBytes, TitleMax: builder.TitleMax, LabelMax: builder.LabelMax,
		MaxItems: studio.MaxItems}
}

func builderIndexing(state studio.Indexing) (bool, int64) {
	if state.Finished.IsZero() {
		return state.Running, 0
	}
	return state.Running, state.Finished.UnixMilli()
}

func builderStreamCheck(c studio.StreamCheck) BuilderStreamCheck {
	return BuilderStreamCheck{Status: c.Status, Reason: c.Reason, Format: c.Format, HTTPStatus: c.HTTPStatus, Playlist: c.Playlist,
		HomeNetwork: c.HomeNetwork, ListenURL: c.ListenURL, Inline: c.Inline, CheckedAt: c.CheckedAt.UnixMilli()}
}

func (a *accountHandlers) builderDraftView(d studio.Draft, lim builder.Limits) BuilderDraftView {
	draft := d.Body.Draft
	if draft.Items == nil {
		draft.Items = []builder.Item{}
	}
	view := BuilderDraftView{ID: d.ID, Revision: d.Revision, UpdatedAt: d.UpdatedAt.UnixMilli(), Draft: draft,
		Plan: []BuilderPart{}, Problems: builder.Validate(draft, lim), Icons: a.draftIcons(draft.Items), CoverImage: a.draftCoverImage(draft.Cover),
		AddFailed: d.Body.AddFailed}
	if view.Problems == nil {
		view.Problems = []builder.Problem{}
	}
	for i, part := range builder.Plan(draft.Items, lim) {
		seconds := 0.0
		for _, it := range part.Items {
			seconds += it.Seconds()
		}
		p := BuilderPart{Number: part.Number, Of: part.Of, Title: studio.PartTitle(draft.Title, part), Items: len(part.Items),
			Seconds: int(math.Round(seconds))}
		if i < len(d.Body.Cards) {
			p.CardID = d.Body.Cards[i]
		}
		view.Plan = append(view.Plan, p)
	}
	if d.Body.Edit != nil {
		editView(&view, d.Body.Edit.CardID)
		view.CardCover = d.Body.Edit.Cover
	}
	return view
}

// editView marks a draft that edits a published card, which stays one card.
func editView(view *BuilderDraftView, cardID string) {
	view.EditCard = cardID
	if len(view.Plan) > 1 {
		view.Problems = append(view.Problems, builder.Problem{Code: builder.CodeCardFull})
	}
	if len(view.Plan) > 0 {
		view.Plan[0].CardID = cardID
	}
}

// draftIcons is the image on this server for each icon the draft's chapters and tracks carry.
func (a *accountHandlers) draftIcons(items []builder.Item) []BuilderIcon {
	icons, seen := []BuilderIcon{}, map[string]bool{}
	add := func(icon string) {
		if icon == "" || seen[icon] {
			return
		}
		seen[icon] = true
		if url := a.artworkURL(yoto.IconImageURL(icon), ""); url != "" {
			icons = append(icons, BuilderIcon{Icon: icon, URL: url})
		}
	}
	for _, it := range items {
		add(it.Icon)
		for _, t := range it.Tracks { // a chapter's own tracks
			add(t.Icon)
		}
	}
	return icons
}

// builderSummary is one draft in the list: what it is, its cover and how its audio stands.
// Ready counts the files that have finished here though the draft still names their
// uploads, since opening the draft, or the server adding it, writes them in.
func (a *accountHandlers) builderSummary(d studio.Draft, lim builder.Limits) BuilderDraftSummary {
	cards := 0
	for _, id := range d.Body.Cards {
		if id != "" {
			cards++
		}
	}
	settled, progress := a.opts.Builder.Standing(d.Body.Draft)
	ready := progress.Waiting == 0 && progress.Failed == 0 && len(builder.Validate(settled, lim)) == 0
	if d.Body.Edit != nil && len(builder.Plan(settled.Items, lim)) > 1 {
		ready = false // an edited card stays one card
	}
	return BuilderDraftSummary{ID: d.ID, Revision: d.Revision, UpdatedAt: d.UpdatedAt.UnixMilli(), Title: d.Body.Title,
		Items: len(d.Body.Items), Cards: cards, Editing: d.Body.Edit != nil, CoverImage: a.summaryCover(d.Body),
		Waiting: progress.Waiting, Failed: progress.Failed, Ready: ready,
		AutoAdd: d.Body.AutoAdd && d.Body.Edit == nil, AddFailed: d.Body.AddFailed}
}

// summaryCover shows a draft's cover in the list: its own, a ready-made one once it is
// chosen, or the cover the edited card had when the draft was opened.
func (a *accountHandlers) summaryCover(b studio.Body) string {
	if image := a.draftCoverImage(b.Cover); image != "" {
		return image
	}
	if image := a.coverURL(yoto.DefaultCoverURL(b.Cover), ""); image != "" || b.Edit == nil || b.Cover != "" {
		return image
	}
	if image := a.draftCoverImage(b.Edit.Cover); image != "" {
		return image
	}
	return a.coverURL(b.Edit.CoverURL, "")
}

func builderAdded(all []studio.Added) []BuilderAdded {
	out := make([]BuilderAdded, 0, len(all))
	for _, a := range all {
		out = append(out, BuilderAdded{LibrarySyncFailed: a.LibrarySyncFailed, Draft: a.Draft, Titles: a.Titles, At: a.At.UnixMilli()})
	}
	return out
}

func builderUpload(u studio.Upload) BuilderUpload {
	return BuilderUpload{ID: u.ID, Title: u.Title, State: u.State, Audio: u.Audio, Error: u.Error}
}

func builderAudio(a studio.Audio) BuilderAudio {
	return BuilderAudio{Audio: a.AudioRef, Title: a.Title, Source: a.Source, SourceCard: a.SourceCard, AddedAt: a.AddedAt.UnixMilli()}
}
