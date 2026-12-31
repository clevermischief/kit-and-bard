package storage

import (
	"encoding/json"

	"kitandbard/internal/history"
)

// storedBookPlace is a play's book place as it is kept: empty when no service said.
func storedBookPlace(book *history.BookPlace) string {
	if book == nil {
		return ""
	}
	data, err := json.Marshal(book)
	if err != nil {
		return ""
	}
	return string(data)
}

// readBookPlace reads a kept book place. One that does not read is shown as none.
func readBookPlace(stored string) *history.BookPlace {
	if stored == "" {
		return nil
	}
	var book history.BookPlace
	if json.Unmarshal([]byte(stored), &book) != nil {
		return nil
	}
	return &book
}
