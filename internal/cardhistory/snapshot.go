// Package cardhistory compares and restores the metadata of published MYO cards.
package cardhistory

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

const MaxBytes = 2 << 20

var ErrInvalid = errors.New("invalid card snapshot")

type Document map[string]any

// Read accepts both the provider envelope and the bare body kept for locally published cards.
func Read(raw []byte, id string) (Document, error) {
	if len(raw) > MaxBytes || !json.Valid(raw) {
		return nil, ErrInvalid
	}
	var d Document
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&d); err != nil || d == nil {
		return nil, ErrInvalid
	}
	if v, ok := d["card"]; ok {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, ErrInvalid
		}
		d = m
	}
	if cid, ok := d["cardId"]; ok && cid != id {
		return nil, ErrInvalid
	}
	for _, k := range []string{"userId", "createdAt", "updatedAt", "lastPlayedAt", "cardId"} {
		delete(d, k)
	}
	cleanMetadata(map[string]any(d))
	return d, nil
}

func Encode(d Document) ([]byte, error) {
	raw, err := json.Marshal(d)
	if err != nil || len(raw) > MaxBytes {
		return nil, ErrInvalid
	}
	return raw, nil
}

func Digest(raw []byte) string { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }

func Compress(raw []byte) ([]byte, error) {
	var b bytes.Buffer
	writer := gzip.NewWriter(&b)
	if _, err := writer.Write(raw); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func Expand(blob []byte, size int64, digest string) (json.RawMessage, error) {
	if size < 2 || size > MaxBytes {
		return nil, ErrInvalid
	}
	r, err := gzip.NewReader(bytes.NewReader(blob))
	if err != nil {
		return nil, ErrInvalid
	}
	defer func() { _ = r.Close() }()
	raw, err := io.ReadAll(io.LimitReader(r, size+1))
	if err != nil || int64(len(raw)) != size || Digest(raw) != digest {
		return nil, ErrInvalid
	}
	return raw, nil
}

func Title(d Document) string { s, _ := d["title"].(string); return strings.TrimSpace(s) }

type Revision struct {
	Number       int64  `json:"number"`
	Digest       string `json:"digest"`
	Source       string `json:"source"`
	ChangedAt    int64  `json:"changed_at"`
	ObservedAt   int64  `json:"observed_at"`
	RestoredFrom int64  `json:"restored_from"`
	Title        string `json:"title"`
}

type Entry struct {
	CardID, Source                      string
	ChangedAt, ObservedAt, RestoredFrom int64
	Body                                []byte
}

func Fingerprint(body []byte, id string) (string, error) {
	d, err := Read(body, id)
	if err != nil {
		return "", err
	}
	raw, err := Encode(d)
	if err != nil {
		return "", err
	}
	return Digest(raw), nil
}
