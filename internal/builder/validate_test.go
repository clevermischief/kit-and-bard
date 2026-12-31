package builder

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func audioItem(title string, seconds float64) Item {
	return Item{Title: title, Icon: "yoto:#icon_1", Audio: &AudioRef{SHA256: "abc123", Format: "opus", Channels: "stereo", Duration: seconds, FileSize: 1000}}
}

func streamItem(title string) Item {
	return Item{Title: title, Stream: &Stream{URL: "https://radio.example/live.mp3"}}
}

func TestValidAcceptsAudioAndStreams(t *testing.T) {
	d := Draft{Title: "Bedtime", Items: []Item{audioItem("One", 600), streamItem("Radio"),
		{Title: "Home server", Label: "🐉 A", Stream: &Stream{URL: "http://192.168.1.20:8000/book.mp3", Format: "aac"}}}}
	if p := Validate(d, DefaultLimits()); len(p) != 0 {
		t.Fatal(p)
	}
}

func TestValidateReportsEveryProblem(t *testing.T) {
	long := strings.Repeat("x", TitleMax+1)
	d := Draft{Title: " ", Items: []Item{
		{Title: long, Icon: "https://icons.example/a.png", WebIcon: "ftp://icons.example/a.png"},
		{Title: "Both", Audio: &AudioRef{SHA256: "a", Format: "opus"}, Stream: &Stream{URL: "https://a.example"}},
		{Title: "Bad audio", Audio: &AudioRef{SHA256: "has space", Format: "", Channels: "quad", Duration: 3601}},
		{Title: "Bad stream", Label: "thirteen char", Stream: &Stream{URL: "ftp://a.example/x"}},
		{Title: "Secret stream", Label: "a\tb", Stream: &Stream{URL: "https://user:pw@a.example/x"}},
		{Title: ""},
	}}
	got := Validate(d, DefaultLimits())
	want := Problems{
		{Item: 0, Code: CodeTitleMissing},
		{Item: 1, Code: CodeItemTitleTooLong}, {Item: 1, Code: CodeIconInvalid}, {Item: 1, Code: CodeWebIconInvalid}, {Item: 1, Code: CodeItemSourceMissing},
		{Item: 2, Code: CodeItemSourceMissing},
		{Item: 3, Code: CodeAudioRefInvalid}, {Item: 3, Code: CodeAudioFormatMissing}, {Item: 3, Code: CodeTrackTooLong},
		{Item: 4, Code: CodeLabelTooLong}, {Item: 4, Code: CodeStreamURLInvalid},
		{Item: 5, Code: CodeLabelInvalid}, {Item: 5, Code: CodeStreamURLInvalid},
		{Item: 6, Code: CodeItemTitleMissing}, {Item: 6, Code: CodeItemSourceMissing},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	if !errors.Is(got, ErrInvalid) || !strings.Contains(got.Error(), "track_too_long (item 3)") {
		t.Fatal(got.Error())
	}
}

func TestValidateEmptyDraft(t *testing.T) {
	got := Validate(Draft{Title: strings.Repeat("é", TitleMax+1)}, DefaultLimits())
	if !reflect.DeepEqual(got, Problems{{Item: 0, Code: CodeTitleTooLong}, {Item: 0, Code: CodeNoItems}}) {
		t.Fatal(got)
	}
}

func TestLoudnormForUsesItemOverride(t *testing.T) {
	on, off := true, false
	d := Draft{Loudnorm: true, Items: []Item{{}, {Loudnorm: &off}, {Loudnorm: &on}}}
	for i, want := range []bool{true, false, true, true} {
		if got := d.LoudnormFor(i); got != want {
			t.Errorf("item %d: %v, want %v", i, got, want)
		}
	}
	if (Draft{}).LoudnormFor(0) {
		t.Error("loudness normalisation must default off")
	}
}

func TestValidatePendingUpload(t *testing.T) {
	d := Draft{Title: "Book", Items: []Item{{Title: "One", Upload: "up_1"}}}
	got := Validate(d, DefaultLimits())
	if !reflect.DeepEqual(got, Problems{{Item: 1, Code: CodeAudioPending}}) {
		t.Fatal(got)
	}
}
