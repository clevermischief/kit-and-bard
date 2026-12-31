package relationships

import "testing"

func pos(n int64) *int64 { return &n }

func seriesCard(id, order string) Record {
	return Record{Card: RelatedCard{ID: id, Title: "Story " + id, Kind: "official"}, ProviderSeries: "A Series", ProviderPosition: order, Setting: SeriesSetting{Mode: "provider"}}
}

func TestSeriesCombinesLocalMYOWithProviderEvidenceWithoutInventingOrder(t *testing.T) {
	myo := seriesCard("M", "")
	myo.Card.Kind = "myo"
	myo.Setting = SeriesSetting{Mode: "local", Title: " a series ", Position: pos(3)}
	rows := []Record{seriesCard("A", "1"), seriesCard("B", "2"), seriesCard("B2", "2"), myo, seriesCard("D", "5"), seriesCard("U", "not reported"), seriesCard("Fraction", "2.5")}
	v, err := Project(rows, "M", 10)
	if err != nil || len(v.Series) != 7 || len(v.Previous) != 2 || len(v.Next) != 1 || v.Next[0].ID != "D" || v.Position == nil || *v.Position != 3 {
		t.Fatal(v, err)
	}
	for _, id := range []string{"U", "Fraction"} {
		v, err := Project(rows, id, 10)
		if err != nil || v.Position != nil || len(v.Previous)+len(v.Next) != 0 {
			t.Fatal("unknown order gained neighbours", v, err)
		}
	}
	rows[3].Setting = SeriesSetting{Mode: "none"}
	v, err = Project(rows, "M", 10)
	if err != nil || v.SeriesTitle != "" || len(v.Series) != 0 {
		t.Fatal(v, err)
	}
}

func TestVersionsAreExplicitAndSuggestionsAreOnlyEvidence(t *testing.T) {
	a, b, c := seriesCard("A", "1"), seriesCard("B", "2"), seriesCard("C", "3")
	a.Card.Title, b.Card.Title = "A Tale", "A Tale"
	a.Author, b.Author = "Writer", "writer"
	c.SourceID = "A"
	v, err := Project([]Record{a, b, c}, "A", 0)
	if err != nil || len(v.Versions) != 0 || len(v.Suggestions) != 2 {
		t.Fatal(v, err)
	}
	a.WorkKey, b.WorkKey = "work-1", "work-1"
	v, err = Project([]Record{a, b, c}, "A", 1)
	if err != nil || len(v.Versions) != 1 || v.Versions[0].ID != "B" || len(v.Suggestions) != 1 || len(v.Series) != 3 {
		t.Fatal("version linking changed series", v, err)
	}
}

func TestRelationshipValidation(t *testing.T) {
	for _, c := range []RelationshipChange{
		{CardID: "A", Action: "link", TargetID: "B"},
		{CardID: "A", Action: "unlink"},
		{CardID: "A", Action: "series", Setting: SeriesSetting{Mode: "provider"}},
		{CardID: "A", Action: "series", Setting: SeriesSetting{Mode: "none"}},
		{CardID: "A", Action: "series", Setting: SeriesSetting{Mode: "local", Title: "Family stories", Position: pos(2)}},
	} {
		if !ValidChange(c) {
			t.Fatal(c)
		}
	}
	for _, c := range []RelationshipChange{
		{CardID: "A", Action: "link", TargetID: "A"},
		{CardID: "A", Revision: -1, Action: "unlink"},
		{CardID: "A", Action: "unlink", TargetID: "B"},
		{CardID: "../A", Action: "unlink"},
		{CardID: "A", Action: "series", Setting: SeriesSetting{Mode: "local", Title: " "}},
		{CardID: "A", Action: "series", Setting: SeriesSetting{Mode: "local", Title: "Series", Position: pos(0)}},
		{CardID: "A", Action: "series", Setting: SeriesSetting{Mode: "local", Title: "Series\n"}},
		{CardID: "A", Action: "series", Setting: SeriesSetting{Mode: "provider", Position: pos(1)}},
	} {
		if ValidChange(c) {
			t.Fatal(c)
		}
	}
}
