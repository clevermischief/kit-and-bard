package i18n

import (
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestEveryLocaleHasTheEnglishKeysAndPlaceholders(t *testing.T) {
	english, err := Load("en")
	if err != nil {
		t.Fatal(err)
	}
	files, err := fs.Glob(locales, "locales/*.json")
	if err != nil || len(files) == 0 {
		t.Fatal("no locales")
	}
	for _, file := range files {
		locale, err := Load(strings.TrimSuffix(strings.TrimPrefix(file, "locales/"), ".json"))
		if err != nil {
			t.Fatal(err)
		}
		want, got := english.Keys(), locale.Keys()
		if !slices.Equal(slices.Sorted(maps.Keys(want)), slices.Sorted(maps.Keys(got))) {
			t.Fatalf("%s keys differ from en", file)
		}
		for key, names := range want {
			if !slices.Equal(slices.Sorted(slices.Values(names)), slices.Sorted(slices.Values(got[key]))) {
				t.Fatalf("%s %s placeholders differ from en", file, key)
			}
		}
	}
}

func TestTextFillsPlaceholdersAndShowsGaps(t *testing.T) {
	c := &Catalog{messages: map[string]string{"a": "{name} is at {level}%"}}
	if got := c.Text("a", "name", "Mini", "level", "18"); got != "Mini is at 18%" {
		t.Fatal(got)
	}
	if c.Text("a", "name", "Mini") != "Mini is at {level}%" || c.Text("missing") != "missing" {
		t.Fatal("a gap was hidden")
	}
	if _, err := Load("xx"); err == nil {
		t.Fatal("unknown locale loaded")
	}
}
