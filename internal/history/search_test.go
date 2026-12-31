package history

import "testing"

func TestSearchTitlesLikeLibrary(t *testing.T) {
	entries := []Entry{
		{ID: "play", CardTitle: "Café Stories", ChapterTitle: "The quiet forest", TrackTitle: "A winter morning"},
		{ID: "other", CardTitle: "Ocean songs"},
	}
	for _, query := range []string{"CAFE", "forets", "forst", "forrest", "forast", "stories morning", "café quiet", "winter-morning", "caf"} {
		got := SearchEntries(entries, query)
		if len(got) != 1 || got[0].ID != "play" {
			t.Errorf("%q: %+v", query, got)
		}
	}
	for _, query := range []string{"unrelated", "forest ocean", "xx", "farests"} {
		if got := SearchEntries(entries, query); len(got) != 0 {
			t.Errorf("%q: %+v", query, got)
		}
	}
	for _, query := range []string{"", "  ", "!!!"} {
		if got := SearchEntries(entries, query); len(got) != 2 {
			t.Errorf("empty terms %q: %+v", query, got)
		}
	}
}
