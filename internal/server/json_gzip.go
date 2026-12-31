package server

import (
	"compress/gzip"
	"encoding/json"
	"net/http"
	"strings"
)

// replyCompressedJSON is replyJSON for the large read-only library answers, gzipped when
// the browser accepts it: the card list and the title index are hundreds of
// kilobytes of text that shrink to a third or less. They carry no secrets, so compressing
// them reveals nothing.
func replyCompressedJSON(w http.ResponseWriter, r *http.Request, status int, value any) {
	if !acceptsGzip(r.Header.Get("Accept-Encoding")) {
		replyJSON(w, status, value)
		return
	}
	compressed, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
	if err != nil {
		replyJSON(w, status, value)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Add("Vary", "Accept-Encoding")
	w.WriteHeader(status)
	_ = json.NewEncoder(compressed).Encode(value)
	_ = compressed.Close()
}

// acceptsGzip reads an Accept-Encoding header: gzip listed without q=0.
func acceptsGzip(header string) bool {
	for part := range strings.SplitSeq(header, ",") {
		name, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		weight, found := strings.CutPrefix(strings.ReplaceAll(params, " ", ""), "q=")
		return !found || strings.Trim(weight, "0.") != ""
	}
	return false
}
