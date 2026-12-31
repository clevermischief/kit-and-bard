package yoto

import (
	"encoding/json"
	"strings"
	"time"
)

func metadataText(raw json.RawMessage, maximum int) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return libraryText(text, maximum)
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return libraryText(strings.Join(list, ", "), maximum)
	}
	var boolean bool
	if json.Unmarshal(raw, &boolean) == nil && string(raw) != "null" {
		if boolean {
			return "true"
		}
		return "false"
	}
	var number json.Number
	if json.Unmarshal(raw, &number) == nil && string(raw) != "null" {
		return libraryText(string(number), maximum)
	}
	return ""
}

func appendAttribute(rows []CardAttribute, key, value string) []CardAttribute {
	if value != "" {
		return append(rows, CardAttribute{key, value})
	}
	return rows
}

func dateText(raw json.RawMessage) string {
	if date := firstDate(raw); date != nil {
		return time.UnixMilli(*date).UTC().Format(time.RFC3339)
	}
	return ""
}

func detailAttributes(meta map[string]json.RawMessage) []CardAttribute {
	rows := []CardAttribute{}
	for _, key := range []string{"author", "authors", "narrators", "readBys", "category", "genres", "musicTypes", "minAge", "maxAge", "languages", "accent", "accents", "abridged", "seriestitle", "seriesorder", "publisher", "isbn", "copyright", "releaseDate"} {
		rows = appendAttribute(rows, key, metadataText(meta[key], 2048))
	}
	var media map[string]json.RawMessage
	if json.Unmarshal(meta["media"], &media) == nil {
		for _, key := range []string{"fileSize", "duration", "format", "bitrate", "hasStreams"} {
			rows = appendAttribute(rows, key, metadataText(media[key], 128))
		}
	}
	status := metadataText(meta["status"], 128)
	if status == "" {
		var object struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(meta["status"], &object) == nil {
			status = libraryText(object.Name, 128)
		}
	}
	return appendAttribute(rows, "status", status)
}

func detailKind(owner string) string {
	if owner == "yoto" {
		return "official"
	}
	if owner != "" {
		return "myo"
	}
	return ""
}

func detailMediaDuration(raw json.RawMessage) *int64 {
	var media struct {
		Duration *int64 `json:"duration"`
	}
	if json.Unmarshal(raw, &media) != nil {
		return nil
	}
	return detailDuration(media.Duration)
}
