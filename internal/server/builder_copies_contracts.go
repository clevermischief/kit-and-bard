package server

import (
	"kitandbard/internal/builder"
	"kitandbard/internal/services"
	"kitandbard/internal/studio"
)

// BuilderCopyPlanPiece is one piece of a connected title as the service plans it:
// where it starts on the title's timeline and how long it is, in seconds, which of the
// title's parts it holds and, when a part was cut, which piece of how many. Bytes is 0
// unless the service gave the size exactly.
type BuilderCopyPlanPiece struct {
	ID      string  `json:"id"`
	Number  int     `json:"number"`
	Title   string  `json:"title"`
	Parts   []int   `json:"parts"`
	OfPart  []int   `json:"of_part"`
	Start   float64 `json:"start"`
	Seconds float64 `json:"seconds"`
	Bytes   int64   `json:"bytes"`
}

// BuilderCopyPlan is a title's pieces for a layout, as Kit & Bard cuts its originals.
type BuilderCopyPlan struct {
	Layout string                 `json:"layout"`
	Pieces []BuilderCopyPlanPiece `json:"pieces"`
}

// BuilderCopyPreparing is the answer while the service is still getting a title's files: ask
// again after Retry-After. Progress is null when the service does not say how far it is.
type BuilderCopyPreparing struct {
	Error    string               `json:"error"`
	Progress *BuilderCopyProgress `json:"progress"`
}

// BuilderCopyProgress is how far a service is with a title's files: waiting with Ahead titles
// before it, or downloading with Received bytes of about Total (0 when unknown).
type BuilderCopyProgress struct {
	State    string `json:"state"`
	Ahead    int    `json:"ahead"`
	Received int64  `json:"received"`
	Total    int64  `json:"total"`
}

func copyPreparing(failure services.Failure) BuilderCopyPreparing {
	out := BuilderCopyPreparing{Error: "service_" + failure.Code}
	switch p := failure.Progress; {
	case p.Waiting:
		out.Progress = &BuilderCopyProgress{State: "waiting", Ahead: p.Ahead}
	case p.Downloading:
		out.Progress = &BuilderCopyProgress{State: "downloading", Received: p.Received, Total: p.Total}
	}
	return out
}

// BuilderCopyRequest starts copying the named pieces of a title onto a draft's tracks. With
// Media it makes them from that kept file instead, at Tempo hundredths of its recorded
// speed, and names no service or title.
type BuilderCopyRequest struct {
	Service  int64    `json:"service"`
	Item     string   `json:"item"`
	Media    int64    `json:"media"`
	Tempo    int      `json:"tempo"`
	Layout   string   `json:"layout"`
	Target   int      `json:"target"`
	Loudnorm bool     `json:"loudnorm"`
	Pieces   []string `json:"pieces"`
}

// BuilderCopyPiece is one piece of a copy job: waiting, copying, transcoding, ready (with
// the reference) or failed (with a code). From and To are where a ready piece really starts
// and ends on its title's timeline, in seconds: a cut moves to a pause.
type BuilderCopyPiece struct {
	ID     string            `json:"id"`
	Number int               `json:"number"`
	Title  string            `json:"title"`
	State  string            `json:"state"`
	Audio  *builder.AudioRef `json:"audio"`
	Error  string            `json:"error"`
	From   float64           `json:"from"`
	To     float64           `json:"to"`
}

// BuilderCopyJob is one title being copied.
type BuilderCopyJob struct {
	ID      string             `json:"id"`
	Service int64              `json:"service"`
	Item    string             `json:"item"`
	Media   int64              `json:"media"`
	Pieces  []BuilderCopyPiece `json:"pieces"`
}

// BuilderCopyRetry names the failed pieces to try again; none means all of them.
type BuilderCopyRetry struct {
	Pieces []string `json:"pieces"`
}

func builderCopyPlan(plan studio.Plan) BuilderCopyPlan {
	out := BuilderCopyPlan{Layout: plan.Layout, Pieces: make([]BuilderCopyPlanPiece, 0, len(plan.Pieces))}
	for _, p := range plan.Pieces {
		piece := BuilderCopyPlanPiece{ID: p.ID, Number: p.Number, Title: p.Title, Parts: p.Parts, OfPart: []int{}, Start: p.Start, Seconds: p.Seconds, Bytes: p.Bytes}
		if p.OfPart != [2]int{} {
			piece.OfPart = []int{p.OfPart[0], p.OfPart[1]}
		}
		out.Pieces = append(out.Pieces, piece)
	}
	return out
}

func builderCopyJob(job studio.CopyJob) BuilderCopyJob {
	out := BuilderCopyJob{ID: job.ID, Service: job.Service, Item: job.Item, Media: job.Media, Pieces: make([]BuilderCopyPiece, 0, len(job.Pieces))}
	for _, p := range job.Pieces {
		out.Pieces = append(out.Pieces, BuilderCopyPiece{ID: p.ID, Number: p.Number, Title: p.Title, State: p.State, Audio: p.Audio, Error: p.Error, From: p.From, To: p.To})
	}
	return out
}
