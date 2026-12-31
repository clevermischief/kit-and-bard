package studio

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// A 24-second recording plays twice but occupies one file on the provider.
// The two track entries, including order and display choices, must survive.
const repeatRequest = `{"cardId":"cardA","title":"Test","metadata":{"media":{"duration":48,"fileSize":1200}},
"content":{"chapters":[
{"key":"02","title":"First","tracks":[{"key":"01","type":"audio","trackUrl":"yoto:#tone","duration":24,"fileSize":600}]},
{"key":"03","title":"Again","tracks":[{"key":"01","type":"audio","trackUrl":"yoto:#tone","duration":24,"fileSize":600}]}]}}`

const repeatReply = `{"card":{"cardId":"cardA","title":"Test","metadata":{"media":{"duration":24,"fileSize":600}},
"content":{"chapters":[
{"key":"02","title":"First","tracks":[{"key":"01","type":"audio","trackUrl":"yoto:#tone","duration":24,"fileSize":600}]},
{"key":"03","title":"Again","ambient":null,"availableFrom":null,"tracks":[{"key":"01","type":"audio","ambient":null,"trackUrl":"yoto:#tone","duration":24,"fileSize":600}]}]}}}`

type repeatWriter struct {
	y     *fakeYoto
	calls int
	reply string
}

func (w *repeatWriter) SaveCardBody(_ context.Context, _ []byte) (string, error) {
	w.calls++
	c := w.y.bodies["cardA"]
	c.Source = json.RawMessage(w.reply)
	w.y.bodies["cardA"] = c
	return "cardA", nil
}

func TestRepeatedAudioReadback(t *testing.T) {
	for name, reply := range map[string]string{
		"verified": repeatReply,
		"title":    strings.Replace(repeatReply, "Again", "Other", 1),
		"audio":    strings.Replace(repeatReply, "#tone", "#other", 1),
		"duration": strings.Replace(repeatReply, `"duration":24`, `"duration":23`, 1),
		"size":     strings.Replace(repeatReply, `"fileSize":600`, `"fileSize":601`, 1),
		"ambient":  strings.Replace(repeatReply, `"ambient":null`, `"ambient":{"colour":"red"}`, 1),
		"order":    strings.NewReplacer(`"02"`, `"03"`, `"03"`, `"02"`).Replace(repeatReply),
	} {
		t.Run(name, func(t *testing.T) {
			checkRepeatedWrite(t, reply, name == "verified")
		})
	}
}

func checkRepeatedWrite(t *testing.T, reply string, verified bool) {
	t.Helper()
	s, store, y, _ := editService(t, time.UnixMilli(400))
	w := &repeatWriter{y: y, reply: reply}
	s.opts.Writer = w
	err := s.writeEdition(t.Context(), y.bodies["cardA"], []byte(repeatRequest), "studio", 0)
	if w.calls != 1 {
		t.Fatalf("writes = %d", w.calls)
	}
	if !verified {
		if !errors.Is(err, ErrSaveUncertain) {
			t.Fatal("mismatch accepted", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := store.Edition(t.Context(), "cardA", 2)
	if err != nil || !sameEdition(recorded, []byte(repeatReply), "cardA") {
		t.Fatal("verified readback missing from history", err)
	}
	if sameEdition([]byte(repeatReply), []byte(repeatRequest), "cardA") {
		t.Fatal("strict restore comparison changed")
	}
}
