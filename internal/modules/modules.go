// Package modules defines local workspace selection without runtime dependencies.
package modules

import (
	"errors"
	"strings"
)

type Selection uint8

const (
	Players Selection = 1
	Studio  Selection = 2
	Both    Selection = Players | Studio

	// PlayersVersion and StudioVersion are the shipped module versions.
	PlayersVersion = "0.1.0"
	StudioVersion  = "0.1.0"
)

func (s Selection) Valid() bool { return s.Normalized() <= Both }

func Parse(raw string) (Selection, error) {
	if raw == "" {
		return Both, nil
	}
	var result Selection
	for _, name := range strings.Split(raw, ",") {
		var next Selection
		switch strings.TrimSpace(name) {
		case "players":
			next = Players
		case "studio":
			next = Studio
		default:
			return 0, errors.New("APP_MODULES must select players, studio, or players,studio")
		}
		if result&next != 0 {
			return 0, errors.New("APP_MODULES must not repeat a module")
		}
		result |= next
	}
	return result, nil
}

// Zero preserves combined defaults for existing constructor/test callers.
func (s Selection) Normalized() Selection {
	if s == 0 {
		return Both
	}
	return s
}
func (s Selection) Players() bool { return s.Normalized()&Players != 0 }
func (s Selection) Studio() bool  { return s.Normalized()&Studio != 0 }
func (s Selection) Names() []string {
	result := make([]string, 0, 2)
	if s.Players() {
		result = append(result, "players")
	}
	if s.Studio() {
		result = append(result, "studio")
	}
	return result
}

// Versions returns the shipped version for each enabled module.
func (s Selection) Versions() map[string]string {
	result := make(map[string]string, 2)
	if s.Players() {
		result["players"] = PlayersVersion
	}
	if s.Studio() {
		result["studio"] = StudioVersion
	}
	return result
}
