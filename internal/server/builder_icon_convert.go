package server

import (
	"encoding/base64"
	"net/http"
	"strconv"

	"kitandbard/internal/icons"
)

// BuilderIconConvertRequest asks for a moving icon from a GIF. Data is the GIF in
// standard base64, at most 10 MiB before encoding. Fit is "box", "contain", "crop" or
// "stretch"; X, Y and Size are the square window in the GIF's own pixels, needed for "box".
// From and To choose the frames, counted from 1 (0 is the first and the last), and Every keeps
// every n-th of them (0 is 1).
type BuilderIconConvertRequest struct {
	Data  string `json:"data"`
	Fit   string `json:"fit"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Size  int    `json:"size"`
	From  int    `json:"from"`
	To    int    `json:"to"`
	Every int    `json:"every"`
}

// maxConvertGIF is the largest GIF converted, as for a fetched picture.
const maxConvertGIF = 10 << 20

// convertBuilderIcon answers the moving icon itself, image/gif, with its frame count and length
// in X-Frames and X-Duration-Ms. Nothing is kept.
func (a *accountHandlers) convertBuilderIcon(w http.ResponseWriter, r *http.Request) {
	var input BuilderIconConvertRequest
	if !a.builderReady(w) || !readJSON(w, r, &input) {
		return
	}
	data, err := base64.StdEncoding.DecodeString(input.Data)
	if err != nil || len(data) > maxConvertGIF || (input.Fit == icons.FitBox && input.Size < 1) || input.From < 0 || input.To < 0 || input.Every < 0 {
		apiError(w, http.StatusBadRequest, "icon_invalid")
		return
	}
	fit := icons.Fit{Mode: input.Fit}
	if input.Fit == icons.FitBox {
		fit.Square = &icons.Square{X: input.X, Y: input.Y, Size: input.Size}
	}
	icon, err := a.opts.Builder.ConvertIcon(r.Context(), data, fit, icons.Frames{From: input.From, To: input.To, Every: input.Every})
	if err != nil {
		iconError(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/gif")
	h.Set("Content-Disposition", "attachment")
	h.Set("Content-Length", strconv.Itoa(len(icon.GIF)))
	h.Set("X-Frames", strconv.Itoa(icon.Frames))
	h.Set("X-Duration-Ms", strconv.FormatInt(icon.Duration.Milliseconds(), 10))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(icon.GIF)
}
