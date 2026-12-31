package library

import "errors"

var ErrPhotoChanged = errors.New("card photo or membership changed")

type PhotoRef struct {
	Key       string
	Preferred bool
}

type PhotoChange struct {
	CardID, Previous, Key, Action string
	JPEG                          []byte
}
