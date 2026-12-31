package storage

import "database/sql"

// PlayerCards composes Players-owned shortcut/bookmark state with explicit local
// library admission. Its SQL is compiled against the isolated Players schema.
type PlayerCards struct {
	read, write *sql.DB
	library     CardAdmission
}

func (s *Store) PlayerCards(library CardAdmission) *PlayerCards {
	return &PlayerCards{read: s.tenant.read, write: s.tenant.write, library: library}
}

func admittedCards(cards []LibraryCardAccess) (map[string]LibraryCardAccess, []string) {
	byID := make(map[string]LibraryCardAccess, len(cards))
	ids := make([]string, 0, len(cards))
	for _, card := range cards {
		byID[card.ID] = card
		ids = append(ids, card.ID)
	}
	return byID, ids
}
