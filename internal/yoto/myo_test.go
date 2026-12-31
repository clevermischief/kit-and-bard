package yoto

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTranscodedReadiness(t *testing.T) {
	answers := []func(http.ResponseWriter){
		func(w http.ResponseWriter) { w.WriteHeader(http.StatusAccepted) },
		func(w http.ResponseWriter) { _, _ = w.Write([]byte(`{"transcode":{"progress":{"phase":"queued"}}}`)) },
		func(w http.ResponseWriter) {
			_, _ = w.Write([]byte(`{"transcode":{"transcodedSha256":"abc","transcodedInfo":{"duration":12.5,"fileSize":900,"format":"opus","channels":1}}}`))
		},
	}
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/media/upload/u%2F1/transcoded" && r.URL.RawPath != "/media/upload/u%2F1/transcoded" {
			t.Errorf("path %q", r.URL.EscapedPath())
		}
		if r.URL.Query().Get("loudnorm") != "false" {
			t.Errorf("query %q", r.URL.RawQuery)
		}
		answers[n](w)
		n++
	}))
	defer srv.Close()
	a := API{HTTP: srv.Client(), Base: srv.URL}
	for range 2 {
		if _, ready, err := a.Transcoded(context.Background(), "at", "u/1", false); ready || err != nil {
			t.Fatalf("ready = %v, err = %v", ready, err)
		}
	}
	tc, ready, err := a.Transcoded(context.Background(), "at", "u/1", false)
	if !ready || err != nil || tc.SHA256 != "abc" || tc.Info.Format != "opus" || tc.Info.ChannelsWord() != "mono" ||
		!strings.Contains(string(tc.Raw), "transcodedInfo") {
		t.Errorf("tc = %+v, ready = %v, err = %v", tc, ready, err)
	}
}

func TestChannelsWord(t *testing.T) {
	for raw, want := range map[string]string{`"mono"`: "mono", `"stereo"`: "stereo", `1`: "mono", `2`: "stereo", `null`: "stereo"} {
		if got := (TranscodedInfo{Channels: json.RawMessage(raw)}).ChannelsWord(); got != want {
			t.Errorf("%s: %q, want %q", raw, got, want)
		}
	}
}

func TestUploadAudioHidesURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "audio/mpeg" || r.Header.Get("Authorization") != "" || r.ContentLength != 3 {
			t.Errorf("headers %v, length %d", r.Header, r.ContentLength)
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	slot := UploadSlot{ID: "u1", URL: srv.URL + "/put?X-Amz-Signature=secret"}
	err := UploadAudio(context.Background(), srv.Client(), slot, AudioFile{Body: strings.NewReader("abc"), Size: 3, ContentType: "audio/mpeg"})
	if err == nil || strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), "403") {
		t.Errorf("err = %v", err)
	}
	srv.Close()
	err = UploadAudio(context.Background(), srv.Client(), slot, AudioFile{Body: strings.NewReader("abc"), Size: 3, ContentType: "audio/mpeg"})
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("err = %v", err)
	}
}

func TestCreateCard(t *testing.T) {
	for _, answer := range []string{`{"card":{"cardId":"c1"}}`, `{"cardId":"c1"}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || r.Method != http.MethodPost || body["title"] != "KB" {
				t.Errorf("%s body %v, err %v", r.Method, body, err)
			}
			content, _ := body["content"].(map[string]any)
			chapters, _ := content["chapters"].([]any)
			track := chapters[0].(map[string]any)["tracks"].([]any)[0].(map[string]any)
			if _, ok := track["duration"]; ok {
				t.Errorf("stream track carries duration: %v", track)
			}
			_, _ = w.Write([]byte(answer))
		}))
		card := Card{Title: "KB", Content: CardContent{Chapters: []Chapter{{Key: "01", Tracks: []Track{
			{Key: "01", Type: "stream", Format: "mp3", TrackURL: "https://radio.example/a.mp3"}}}}}}
		id, err := API{HTTP: srv.Client(), Base: srv.URL}.CreateCard(context.Background(), "at", card)
		if id != "c1" || err != nil {
			t.Errorf("%s: id %q, err %v", answer, id, err)
		}
		srv.Close()
	}
}

func TestUserIcons(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/media/displayIcons/user/me" || r.Header.Get("Authorization") != "Bearer at" {
			t.Errorf("path %q auth %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"displayIcons":[{"mediaId":"m1","createdAt":"2026-10-17T14:55:43.833Z","userId":"u","public":false,"url":"https://x/icons/m1"},{"mediaId":"m2"}]}`))
	}))
	defer srv.Close()
	got, err := API{HTTP: srv.Client(), Base: srv.URL}.UserIcons(context.Background(), "at")
	if err != nil || len(got) != 2 || got[0].MediaID != "m1" || got[0].CreatedAt != "2026-10-17T14:55:43.833Z" || got[1].CreatedAt != "" {
		t.Fatalf("icons %+v, err %v", got, err)
	}
}

func TestUploadIconSendsTheImageAsIs(t *testing.T) {
	answers := []string{
		`{"displayIcon":{"mediaId":"m1","userId":"u","displayIconId":"d1","url":"https://x/icons/m1","new":true}}`,
		`{"displayIcon":{"_id":"d1","mediaId":"m1","userId":"u","createdAt":"2026-11-01T00:00:00Z","displayIconId":"d1","url":{}}}`,
	}
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.URL.Path != "/media/displayIcons/user/me/upload" ||
			r.URL.Query().Get("autoConvert") != "false" || r.Header.Get("Content-Type") != "image/png" ||
			r.Header.Get("Authorization") != "Bearer at" || string(body) != "png" {
			t.Errorf("%s %s %v %q", r.Method, r.URL, r.Header, body)
		}
		_, _ = w.Write([]byte(answers[n]))
		n++
	}))
	defer srv.Close()
	a := API{HTTP: srv.Client(), Base: srv.URL}
	first, err := a.UploadIcon(context.Background(), "at", []byte("png"), "image/png", false)
	if err != nil || first.MediaID != "m1" || first.DisplayIconID != "d1" || !first.New {
		t.Fatalf("first = %+v, err = %v", first, err)
	}
	again, err := a.UploadIcon(context.Background(), "at", []byte("png"), "image/png", false)
	if err != nil || again.MediaID != "m1" || again.New || !strings.Contains(string(again.Raw), "createdAt") {
		t.Errorf("again = %+v, err = %v", again, err)
	}
}

func TestUploadIconRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	a := API{HTTP: srv.Client(), Base: srv.URL}
	var apiErr *APIError
	if _, err := a.UploadIcon(context.Background(), "at", []byte("gif"), "image/gif", false); !errors.As(err, &apiErr) || apiErr.Status != 400 {
		t.Errorf("err = %v", err)
	}
}
