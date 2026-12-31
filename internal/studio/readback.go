package studio

import (
	"encoding/json"
	"reflect"
	"strings"

	"kitandbard/internal/cardhistory"
)

// verifiedWrite compares the provider's readback with the body sent once.
// Keep history, conflict detection and restore previews on the original documents.
func verifiedWrite(received, sent []byte, id string) bool {
	actual, err := cardhistory.Read(received, id)
	if err != nil {
		return false
	}
	expected, err := cardhistory.Read(sent, id)
	if err != nil {
		return false
	}
	dropEmptyDefaults(actual)
	dropEmptyDefaults(expected)
	if reflect.DeepEqual(actual, expected) {
		return true
	}
	if !matchRepeatedAudio(actual, expected) {
		return false
	}
	return reflect.DeepEqual(actual, expected)
}

// New chapters can acquire null defaults on save. Preserve any non-null value.
func dropEmptyDefaults(doc cardhistory.Document) {
	for _, row := range list(object(doc, "content"), "chapters") {
		chapter, _ := row.(map[string]any)
		if chapter["availableFrom"] == nil {
			delete(chapter, "availableFrom")
		}
		if chapter["ambient"] == nil {
			delete(chapter, "ambient")
		}
		for _, entry := range list(chapter, "tracks") {
			track, _ := entry.(map[string]any)
			if track["ambient"] == nil {
				delete(track, "ambient")
			}
		}
	}
}

// The builder sums playing time across every occurrence. The provider can
// report each distinct uploaded recording once. Accept exactly those two
// sums, and only if all chapter and track data also compare equal.
func matchRepeatedAudio(actual, expected cardhistory.Document) bool {
	chapters := list(object(expected, "content"), "chapters")
	full := chapterTotals(chapters)
	distinct, ok := distinctAudio(chapters)
	if !ok || distinct.tracks >= full.tracks {
		return false
	}
	got := object(object(actual, "metadata"), "media")
	want := object(object(expected, "metadata"), "media")
	if !hasTotals(got, distinct) || !hasTotals(want, full) {
		return false
	}
	got["duration"], got["fileSize"] = want["duration"], want["fileSize"]
	return true
}

func hasTotals(media map[string]any, totals cardTotals) bool {
	size, ok := media["fileSize"].(json.Number)
	if !ok {
		return false
	}
	n, err := size.Int64()
	return err == nil && n == totals.bytes && number(media["duration"]) == totals.seconds
}

func distinctAudio(chapters []any) (cardTotals, bool) {
	seen := map[string]cardTotals{}
	var result cardTotals
	for _, row := range chapters {
		chapter, _ := row.(map[string]any)
		for _, entry := range list(chapter, "tracks") {
			url, file, valid := audioFile(entry)
			if !valid {
				return cardTotals{}, false
			}
			if previous, exists := seen[url]; exists {
				if previous != file {
					return cardTotals{}, false
				}
				continue
			}
			seen[url] = file
			result.tracks++
			result.bytes += file.bytes
			result.seconds += file.seconds
		}
	}
	return result, true
}

func audioFile(entry any) (string, cardTotals, bool) {
	track, _ := entry.(map[string]any)
	url, _ := track["trackUrl"].(string)
	if track["type"] != "audio" || !strings.HasPrefix(url, "yoto:#") || url == "yoto:#" {
		return "", cardTotals{}, false
	}
	size, _ := track["fileSize"].(json.Number)
	n, err := size.Int64()
	seconds := number(track["duration"])
	return url, cardTotals{tracks: 1, bytes: n, seconds: seconds}, err == nil && n > 0 && seconds > 0
}
