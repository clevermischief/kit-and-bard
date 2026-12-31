package server

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// The published reference documents every Herald route and nothing else, so a client
// built from it never meets a missing or undocumented route.
func TestHeraldReferenceMatchesTheRoutes(t *testing.T) {
	raw, err := os.ReadFile("../../web/public/docs/herald-openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Servers []struct {
			URL string `json:"url"`
		} `json:"servers"`
		Paths map[string]map[string]struct {
			Permission string `json:"x-permission"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Servers) != 1 || doc.Servers[0].URL+"/" != heraldPrefix {
		t.Fatal("the reference points at another address", doc.Servers)
	}
	documented := []string{}
	for path, methods := range doc.Paths {
		for method, op := range methods {
			documented = append(documented, strings.ToUpper(method)+" "+path)
			if op.Permission == "" {
				t.Error("no x-permission for", method, path)
			}
		}
	}
	mounted := []string{}
	for _, route := range (&accountHandlers{}).heraldRoutes() {
		mounted = append(mounted, route.method+" "+route.path)
	}
	slices.Sort(documented)
	slices.Sort(mounted)
	if !slices.Equal(documented, mounted) {
		t.Fatalf("reference and routes differ:\ndocumented %v\nmounted    %v", documented, mounted)
	}
}
