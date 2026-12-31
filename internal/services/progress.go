package services

import (
	"encoding/json"
	"io"
)

const (
	maxRefusal = 64 << 10
	maxAhead   = 100000
)

// Progress is how far a service is with a title's files while they are not ready (the
// media-catalog contract's files part). The zero value is a service that does not say.
type Progress struct {
	Waiting     bool // it has not begun
	Downloading bool
	Ahead       int   // titles that come first, while waiting
	Received    int64 // bytes so far, while downloading
	Total       int64 // about how many there will be; 0 when unknown
}

type wireProgress struct {
	State    string `json:"state"`
	Ahead    int    `json:"ahead"`
	Received int64  `json:"received_bytes"`
	Total    int64  `json:"total_bytes"`
}

// progressOf reads only the contract's progress fields from a refusal that asked the caller
// to come back. Anything missing or out of range is a service that does not say: progress
// never turns a wait into a failure.
func progressOf(body io.Reader) Progress {
	data, err := io.ReadAll(io.LimitReader(body, maxRefusal+1))
	var w wireProgress
	if err != nil || len(data) > maxRefusal || json.Unmarshal(data, &w) != nil || w.State == "" {
		return Progress{}
	}
	if w.Ahead < 0 || w.Ahead > maxAhead || w.Received < 0 || w.Received > MaxFileBytes || w.Total < 0 || w.Total > MaxFileBytes {
		return Progress{}
	}
	if w.State != "downloading" { // a state this caller does not know is a wait
		return Progress{Waiting: true, Ahead: w.Ahead}
	}
	return Progress{Downloading: true, Received: w.Received, Total: w.Total}
}
