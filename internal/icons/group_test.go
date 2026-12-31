package icons

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"testing"
)

// changed is red with the first n pixels of the top rows turned to c.
func changed(n int, c color.NRGBA) map[image.Point]color.NRGBA {
	m := map[image.Point]color.NRGBA{}
	for i := range n {
		m[image.Pt(i%16, i/16)] = c
	}
	return m
}

func TestArrangeFoldsIdenticalAndGroupsVariants(t *testing.T) {
	blue := color.NRGBA{B: 200, A: 255}
	prints := map[string]Pixels{
		"yoto:#named":   fingerprint(t, still(t, red, nil)),
		"yoto:#upload":  fingerprint(t, still(t, red, nil)),
		"yoto:#tweak":   fingerprint(t, still(t, red, changed(VariantPixels, blue))),
		"yoto:#far":     fingerprint(t, still(t, green, nil)),
		"yoto:#unknown": {},
	}
	list := Merge(
		[]Icon{{Ref: "yoto:#upload", Sources: FromCards, Uses: []Use{{CardID: "a", Title: "Fire"}}}},
		[]Icon{{Ref: "yoto:#upload", Sources: FromUploads}, {Ref: "yoto:#far", Sources: FromUploads}},
		[]Icon{{Ref: "yoto:#named", Title: "Apple", Sources: FromYoto}, {Ref: "yoto:#tweak", Title: "Zebra", Sources: FromYoto},
			{Ref: "yoto:#unknown", Title: "Bee", Sources: FromYoto}},
	)
	got := Arrange(list, prints)
	refs := make([]string, 0, len(got))
	for _, icon := range got {
		refs = append(refs, icon.Ref)
	}
	// The used upload keeps its reference and takes the Yoto name; its variant follows it.
	if want := []string{"yoto:#upload", "yoto:#tweak", "yoto:#unknown", "yoto:#far"}; !slices.Equal(refs, want) {
		t.Fatalf("order %v, want %v", refs, want)
	}
	first := got[0]
	if first.Title != "Apple" || first.Sources != FromCards|FromUploads|FromYoto || first.Count != 1 ||
		!slices.Equal(first.SameAs, []string{"yoto:#named"}) || first.Group != 1 || got[1].Group != 1 {
		t.Fatalf("folded icon %+v, variant %+v", first, got[1])
	}
	if got[2].Group != 0 || got[3].Group != 0 || got[2].Width != 0 || first.Width != 16 || first.Frames != 1 {
		t.Fatalf("ungrouped %+v %+v", got[2], got[3])
	}
}

func TestArrangeKeepsYotoReferenceOnATie(t *testing.T) {
	prints := map[string]Pixels{"yoto:#upload": fingerprint(t, still(t, red, nil)), "yoto:#named": fingerprint(t, still(t, red, nil))}
	got := Arrange(Merge([]Icon{{Ref: "yoto:#upload", Sources: FromUploads}, {Ref: "yoto:#named", Title: "Apple", Sources: FromYoto}}), prints)
	if len(got) != 1 || got[0].Ref != "yoto:#named" || !slices.Equal(got[0].SameAs, []string{"yoto:#upload"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestVariantGroupsStaySmall(t *testing.T) {
	prints := map[string]Pixels{}
	var list []Icon
	for i := range MaxVariants + 5 {
		ref := fmt.Sprintf("yoto:#icon%02d", i)
		// Each differs from red in its own single pixel, so all are near one another.
		prints[ref] = fingerprint(t, still(t, red, map[image.Point]color.NRGBA{image.Pt(i%16, i/16): green}))
		list = append(list, Icon{Ref: ref, Sources: FromUploads})
	}
	got := Arrange(Merge(list), prints)
	sizes := map[int]int{}
	for _, icon := range got {
		sizes[icon.Group]++
	}
	if sizes[1] != MaxVariants || sizes[2] != 5 {
		t.Fatalf("group sizes %v", sizes)
	}
}
