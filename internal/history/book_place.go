package history

// BookPlace is where a connected service said the sound was in its title at the start and at
// the end of one play of a stream track: the chapter and the place in the whole title.
// Start is the first reading taken during the play and End the latest, so a play that began
// before the service was first read starts a few seconds in. What happened between the two
// (skips, going back) is not kept.
type BookPlace struct {
	Start PlaceAt `json:"start"`
	End   PlaceAt `json:"end"`
}

// PlaceAt is one reading of a service's clocks, as they stood at At (milliseconds). A part or
// clock the service did not give is left out.
type PlaceAt struct {
	At           int64  `json:"at"`
	Part         int64  `json:"part,omitempty"`
	PartTitle    string `json:"part_title,omitempty"`
	PartPosition *int64 `json:"part_position_ms,omitempty"`
	PartLength   int64  `json:"part_length_ms,omitempty"`
	Position     *int64 `json:"position_ms,omitempty"`
	Length       int64  `json:"length_ms,omitempty"`
}

// NotePlace records a service's reading on the play the player is in now, when it is on the
// same card, chapter and track. A reading for anything else, or on a player that is not
// playing or not being recorded, changes nothing.
func (s *Service) NotePlace(player, card, chapter, track string, place PlaceAt) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.states[player]
	entry := state.entry
	if !ok || !state.playing || s.recording[player].paused || entry.ID == "" || place.At < entry.StartedAt ||
		entry.CardID != card || entry.ChapterKey != chapter || entry.TrackKey != track {
		return
	}
	next := BookPlace{Start: place, End: place}
	if entry.Book != nil {
		if place.At < entry.Book.End.At {
			return
		}
		next.Start = entry.Book.Start
	}
	entry.Book = &next
	state.entry = entry
	s.queueChanges(player, state, []Entry{entry})
}

// joinBook is the book place of two fragments of one play shown as one: where the first
// started and where the last ended.
func joinBook(first, last *BookPlace) *BookPlace {
	switch {
	case first == nil:
		return last
	case last == nil:
		return first
	}
	return &BookPlace{Start: first.Start, End: last.End}
}
