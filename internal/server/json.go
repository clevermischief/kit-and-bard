package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func replyJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func apiError(w http.ResponseWriter, status int, code string) {
	if status >= http.StatusInternalServerError {
		if rec, ok := w.(errorCodeRecorder); ok {
			rec.recordErrorCode(code)
		}
		if reqID := w.Header().Get("X-Request-ID"); reqID != "" {
			replyJSON(w, status, struct {
				Error     string `json:"error"`
				RequestID string `json:"request_id"`
			}{code, reqID})
			return
		}
	}
	replyJSON(w, status, struct {
		Error string `json:"error"`
	}{code})
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	err := d.Decode(target)
	if err == nil {
		var extra any
		err = d.Decode(&extra)
		if err == io.EOF {
			return true
		}
	}
	var max *http.MaxBytesError
	if errors.As(err, &max) {
		apiError(w, http.StatusRequestEntityTooLarge, "body_too_large")
	} else {
		apiError(w, http.StatusBadRequest, "invalid_request")
	}
	return false
}
