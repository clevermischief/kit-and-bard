package backup

import (
	_ "embed"
	"errors"
	"log/slog"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Password is the parent's backup password. It is never stored or logged.
type Password string

func (Password) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// Password rules follow NIST SP 800-63B-4 for a password used alone: a length range, a
// blocklist and no composition rules. Each code point counts as one character.
const (
	MinPassword = 15
	MaxPassword = 128
	// minDistinct treats a password of fewer different characters as repetitive.
	minDistinct = 5
)

var (
	ErrPasswordShort      = errors.New("password_too_short")
	ErrPasswordLong       = errors.New("password_too_long")
	ErrPasswordCharacters = errors.New("password_characters") // control characters cannot be typed into an unzip tool
	ErrPasswordCommon     = errors.New("password_common")
	ErrPasswordRepetitive = errors.New("password_repetitive")
	ErrPasswordSequential = errors.New("password_sequential")
	ErrPasswordContext    = errors.New("password_context")
)

//go:embed common-passwords.txt
var commonPasswords string

// contextWords are this app's names: NIST lists the service's name as a context word.
func contextWords() []string {
	return []string{"kitandbard", "kit and bard", "kit-and-bard", "kit&bard", "kit & bard", "kit_and_bard", "yoto"}
}

// sequences are runs a password must not be a piece of: alphabet, digits and keyboard rows,
// each also reversed by the caller.
func sequences() []string {
	return []string{
		"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz",
		"0123456789012345678901234567890123456789",
		"qwertyuiopasdfghjklzxcvbnmqwertyuiopasdfghjklzxcvbnm",
		"1qaz2wsx3edc4rfv5tgb6yhn7ujm8ik9ol0p1qaz2wsx3edc4rfv5tgb6yhn7ujm8ik9ol0p",
		"qazwsxedcrfvtgbyhnujmikolpqazwsxedcrfvtgbyhnujmikolp",
		"1q2w3e4r5t6y7u8i9o0p1q2w3e4r5t6y7u8i9o0p",
	}
}

// Check reports the first rule a password breaks, or nil.
func (p Password) Check() error {
	s := string(p)
	n := utf8.RuneCountInString(s)
	switch {
	case !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl):
		return ErrPasswordCharacters
	case n < MinPassword:
		return ErrPasswordShort
	case n > MaxPassword:
		return ErrPasswordLong
	}
	lower := strings.ToLower(s)
	for _, word := range contextWords() {
		if strings.Contains(lower, word) {
			return ErrPasswordContext
		}
	}
	if repetitive(lower) {
		return ErrPasswordRepetitive
	}
	if sequential(lower) {
		return ErrPasswordSequential
	}
	if common(lower) {
		return ErrPasswordCommon
	}
	return nil
}

func common(lower string) bool {
	for line := range strings.Lines(commonPasswords) {
		if strings.TrimSuffix(line, "\n") == lower {
			return true
		}
	}
	return false
}

// repetitive is too few different characters, or one short piece repeated.
func repetitive(s string) bool {
	runes := []rune(s)
	distinct := map[rune]bool{}
	for _, r := range runes {
		distinct[r] = true
	}
	if len(distinct) < minDistinct {
		return true
	}
	for size := 1; size <= len(runes)/2; size++ {
		if len(runes)%size == 0 && strings.Repeat(string(runes[:size]), len(runes)/size) == s {
			return true
		}
	}
	return false
}

func sequential(s string) bool {
	for _, run := range sequences() {
		if strings.Contains(run, s) || strings.Contains(reverse(run), s) {
			return true
		}
	}
	return false
}

func reverse(s string) string {
	runes := []rune(s)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}
