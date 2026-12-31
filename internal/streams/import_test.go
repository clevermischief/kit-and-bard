package streams

import (
	"net/http"
	"testing"
)

type transportProbe string

func (p transportProbe) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{Status: string(p)}, nil
}
func TestImportScope(t *testing.T) {
	c := NewImportClient()
	tr := c.Transport.(*importTransport)
	tr.RoundTripper = transportProbe("public")
	tr.home.Transport = transportProbe("home")
	for _, test := range []struct{ source, next, want string }{
		{"https://station.example", "http://nas.local", "public"},
		{"http://nas.local", "http://nas.local/song", "home"},
		{"http://nas.local", "http://other.local", "public"},
		{"http://nas.local", "https://station.example", "public"},
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, test.next, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := SourceClient(c, test.source).Transport.RoundTrip(req)
		if err != nil || res.Status != test.want {
			t.Fatal(test, err)
		}
		if res.Body != nil {
			_ = res.Body.Close()
		}
	}
}
