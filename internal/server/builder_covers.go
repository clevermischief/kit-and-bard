package server

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"

	"kitandbard/internal/builder"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

// BuilderCover is one of Yoto's ready-made MYO covers; Image is its tile on this
// server, "" when there is no artwork cache.
type BuilderCover struct {
	Name    string `json:"name"`
	Picture string `json:"picture"`
	Colour  string `json:"colour"`
	Image   string `json:"image"`
}

// BuilderCoverList is every ready-made cover, picture by picture.
type BuilderCoverList struct {
	Covers []BuilderCover `json:"covers"`
}

// builderCovers lists the ready-made covers. Registering their addresses lets the artwork
// cache fetch each picture the first time a browser asks for it.
func (a *accountHandlers) builderCovers(w http.ResponseWriter, _ *http.Request) {
	if !a.builderReady(w) {
		return
	}
	covers := yoto.DefaultCovers()
	out := BuilderCoverList{Covers: make([]BuilderCover, 0, len(covers))}
	for _, c := range covers {
		out.Covers = append(out.Covers, BuilderCover{Name: c.Name, Picture: c.Picture, Colour: c.Colour, Image: a.coverURL(c.URL, "")})
	}
	replyJSON(w, http.StatusOK, out)
}

// BuilderCoverBackground fills the card where the picture does not; colour is "#rrggbb".
type BuilderCoverBackground struct {
	Kind   string `json:"kind"`
	Colour string `json:"colour"`
}

// BuilderCoverPicture is a picture on a cover: its centre and width as fractions of the card.
type BuilderCoverPicture struct {
	Picture    string  `json:"picture"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Width      float64 `json:"width"`
	Turn       float64 `json:"turn"`
	Flip       bool    `json:"flip"`
	CropX      float64 `json:"crop_x"`
	CropY      float64 `json:"crop_y"`
	CropWidth  float64 `json:"crop_width"`
	CropHeight float64 `json:"crop_height"`
	Shape      string  `json:"shape"`
}

// BuilderCoverDesign is how a cover was made, so it can be changed later.
type BuilderCoverDesign struct {
	Version    int                    `json:"version"`
	Background BuilderCoverBackground `json:"background"`
	Pictures   []BuilderCoverPicture  `json:"pictures"`
	Texts      []BuilderCoverText     `json:"texts"`
	Mark       *BuilderCoverMark      `json:"mark,omitempty"`
}

// BuilderCoverText is words on a cover: their centre, and the letters' size as a fraction of
// the card's width.
type BuilderCoverText struct {
	Text   string  `json:"text"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Size   float64 `json:"size"`
	Font   string  `json:"font"`
	Colour string  `json:"colour"`
	Effect string  `json:"effect"`
}

// BuilderCoverMark shows which book of a series a card is.
type BuilderCoverMark struct {
	Kind   string `json:"kind"`
	At     string `json:"at"`
	Name   string `json:"name"`
	Number string `json:"number"`
	Colour string `json:"colour"`
	Font   string `json:"font"`
}

// BuilderCoverSeries is how a series was last marked.
type BuilderCoverSeries struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	At     string `json:"at"`
	Colour string `json:"colour"`
	Font   string `json:"font"`
}

type BuilderCoverSeriesList struct {
	Series []BuilderCoverSeries `json:"series"`
}

// BuilderCoverRequest keeps a finished cover: a PNG or JPEG the browser drew at the card's
// shape, in standard base64, and its design.
type BuilderCoverRequest struct {
	Design BuilderCoverDesign `json:"design"`
	Image  string             `json:"image"`
}

// BuilderKeptCover is a cover kept on this server: Cover goes in the draft, Image shows it.
type BuilderKeptCover struct {
	Cover  string             `json:"cover"`
	Image  string             `json:"image"`
	Design BuilderCoverDesign `json:"design"`
}

// BuilderCoverPictureRequest keeps a picture for a design, in standard base64.
type BuilderCoverPictureRequest struct {
	Data string `json:"data"`
}

// BuilderCoverPictureKept names a picture kept for a design, by its SHA-256.
type BuilderCoverPictureKept struct {
	Picture string `json:"picture"`
}

// BuilderCoverKeeping keeps the covers made in Studio and the pictures behind them.
type BuilderCoverKeeping interface {
	SaveCover(ctx context.Context, design studio.CoverDesign, image []byte) (studio.Cover, error)
	Cover(ctx context.Context, id int64) (studio.Cover, error)
	SaveCoverPicture(ctx context.Context, data []byte) (string, error)
	CoverPicture(ctx context.Context, digest string) (studio.CoverFile, error)
	CoverSeries(ctx context.Context) ([]studio.CoverSeries, error)
}

func (a *accountHandlers) mountCovers(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/builder/covers", a.require(true, http.HandlerFunc(a.builderCovers)))
	mux.Handle("POST /api/v1/builder/covers", a.require(true, http.HandlerFunc(a.keepBuilderCover)))
	mux.Handle("GET /api/v1/builder/covers/{id}", a.require(true, http.HandlerFunc(a.builderKeptCover)))
	mux.Handle("GET /api/v1/builder/covers/{id}/image", a.require(true, http.HandlerFunc(a.builderKeptCoverImage)))
	mux.Handle("GET /api/v1/builder/cover-series", a.require(true, http.HandlerFunc(a.builderCoverSeries)))
	mux.Handle("POST /api/v1/builder/cover-pictures", a.require(true, http.HandlerFunc(a.keepCoverPicture)))
	mux.Handle("GET /api/v1/builder/cover-pictures/{sha}", a.require(true, http.HandlerFunc(a.coverPicture)))
}

// keepBuilderCover keeps a finished cover here. It goes to Yoto when the card is made.
func (a *accountHandlers) keepBuilderCover(w http.ResponseWriter, r *http.Request) {
	var input BuilderCoverRequest
	if !a.builderReady(w) || !readJSON(w, r, &input) {
		return
	}
	image, err := base64.StdEncoding.DecodeString(input.Image)
	if err != nil {
		apiError(w, http.StatusBadRequest, "cover_invalid")
		return
	}
	c, err := a.opts.Builder.SaveCover(r.Context(), coverDesign(input.Design), image)
	if err != nil {
		builderError(w, err)
		return
	}
	replyJSON(w, http.StatusCreated, keptCoverView(c))
}

func coverDesign(in BuilderCoverDesign) studio.CoverDesign {
	d := studio.CoverDesign{Version: in.Version, Background: studio.CoverBackground(in.Background)}
	for _, p := range in.Pictures {
		d.Pictures = append(d.Pictures, studio.CoverDesignPicture(p))
	}
	for _, t := range in.Texts {
		d.Texts = append(d.Texts, studio.CoverDesignText(t))
	}
	if in.Mark != nil {
		mark := studio.CoverMark(*in.Mark)
		d.Mark = &mark
	}
	return d
}

// builderCoverSeries lists the series looks to offer, last used first.
func (a *accountHandlers) builderCoverSeries(w http.ResponseWriter, r *http.Request) {
	if !a.builderReady(w) {
		return
	}
	looks, err := a.opts.Builder.CoverSeries(r.Context())
	if err != nil {
		builderError(w, err)
		return
	}
	out := BuilderCoverSeriesList{Series: make([]BuilderCoverSeries, len(looks))}
	for i, look := range looks {
		out.Series[i] = BuilderCoverSeries(look)
	}
	replyJSON(w, http.StatusOK, out)
}

func (a *accountHandlers) builderKeptCover(w http.ResponseWriter, r *http.Request) {
	if c, ok := a.keptCover(w, r); ok {
		replyJSON(w, http.StatusOK, keptCoverView(c))
	}
}

func (a *accountHandlers) builderKeptCoverImage(w http.ResponseWriter, r *http.Request) {
	if c, ok := a.keptCover(w, r); ok {
		replyCoverFile(w, c.Image)
	}
}

func (a *accountHandlers) keptCover(w http.ResponseWriter, r *http.Request) (studio.Cover, bool) {
	if !a.builderReady(w) {
		return studio.Cover{}, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		apiError(w, http.StatusBadRequest, "invalid_builder_request")
		return studio.Cover{}, false
	}
	c, err := a.opts.Builder.Cover(r.Context(), id)
	return c, coverFound(w, err)
}

func (a *accountHandlers) keepCoverPicture(w http.ResponseWriter, r *http.Request) {
	var input BuilderCoverPictureRequest
	if !a.builderReady(w) || !readJSON(w, r, &input) {
		return
	}
	data, err := base64.StdEncoding.DecodeString(input.Data)
	if err != nil {
		apiError(w, http.StatusBadRequest, "cover_invalid")
		return
	}
	digest, err := a.opts.Builder.SaveCoverPicture(r.Context(), data)
	if err != nil {
		builderError(w, err)
		return
	}
	replyJSON(w, http.StatusCreated, BuilderCoverPictureKept{Picture: digest})
}

func (a *accountHandlers) coverPicture(w http.ResponseWriter, r *http.Request) {
	if !a.builderReady(w) {
		return
	}
	f, err := a.opts.Builder.CoverPicture(r.Context(), r.PathValue("sha"))
	if coverFound(w, err) {
		replyCoverFile(w, f)
	}
}

func coverFound(w http.ResponseWriter, err error) bool {
	if errors.Is(err, studio.ErrNotFound) {
		apiError(w, http.StatusNotFound, "cover_not_found")
	} else if err != nil {
		builderError(w, err)
	}
	return err == nil
}

// replyCoverFile serves private Studio artwork without retaining a browser copy.
func replyCoverFile(w http.ResponseWriter, f studio.CoverFile) {
	h := w.Header()
	h.Set("Content-Type", f.ContentType)
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(f.Data)))
	_, _ = w.Write(f.Data)
}

func keptCoverImage(id int64) string {
	return "/api/v1/builder/covers/" + strconv.FormatInt(id, 10) + "/image"
}

func keptCoverView(c studio.Cover) BuilderKeptCover {
	view := BuilderKeptCover{Cover: builder.KeptCover(c.ID), Image: keptCoverImage(c.ID), Design: BuilderCoverDesign{Version: c.Design.Version,
		Background: BuilderCoverBackground(c.Design.Background), Pictures: make([]BuilderCoverPicture, 0, len(c.Design.Pictures)),
		Texts: make([]BuilderCoverText, 0, len(c.Design.Texts))}}
	for _, p := range c.Design.Pictures {
		view.Design.Pictures = append(view.Design.Pictures, BuilderCoverPicture(p))
	}
	for _, t := range c.Design.Texts {
		view.Design.Texts = append(view.Design.Texts, BuilderCoverText(t))
	}
	if c.Design.Mark != nil {
		mark := BuilderCoverMark(*c.Design.Mark)
		view.Design.Mark = &mark
	}
	return view
}

// draftCoverImage shows a draft's own cover: one kept here, or one already on Yoto. A
// ready-made cover's picture comes with the list of them.
func (a *accountHandlers) draftCoverImage(cover string) string {
	if id, ok := builder.KeptCoverID(cover); ok {
		return keptCoverImage(id)
	}
	if url := yoto.UploadedCoverURL(cover); url != "" {
		return a.coverURL(url, "")
	}
	return ""
}
