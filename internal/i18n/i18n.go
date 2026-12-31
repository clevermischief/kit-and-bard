// Package i18n holds text the server writes itself, such as alerts, which never pass
// through the web app's Paraglide catalog. Each locale is a flat JSON table of keys to
// messages with {name} placeholders, mirroring web/messages. Only English exists for now;
// adding a language means adding locales/<code>.json with the same keys.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

//go:embed locales/*.json
var locales embed.FS

var placeholder = regexp.MustCompile(`\{([a-z_]+)\}`)

// Catalog is one locale's messages.
type Catalog struct {
	messages map[string]string
}

// Load reads a locale table.
func Load(locale string) (*Catalog, error) {
	raw, err := locales.ReadFile("locales/" + locale + ".json")
	if err != nil {
		return nil, fmt.Errorf("unknown locale %q", locale)
	}
	var messages map[string]string
	if err := json.Unmarshal(raw, &messages); err != nil {
		return nil, fmt.Errorf("invalid locale %q: %w", locale, err)
	}
	return &Catalog{messages: messages}, nil
}

// Text fills a message's placeholders from name/value pairs. A missing key returns the key
// itself and a missing value leaves its placeholder, so a gap is visible rather than silent;
// tests check every key and placeholder in use.
func (c *Catalog) Text(key string, pairs ...string) string {
	message, ok := c.messages[key]
	if !ok {
		return key
	}
	values := map[string]string{}
	for i := 0; i+1 < len(pairs); i += 2 {
		values[pairs[i]] = pairs[i+1]
	}
	return placeholder.ReplaceAllStringFunc(message, func(token string) string {
		if value, ok := values[strings.Trim(token, "{}")]; ok {
			return value
		}
		return token
	})
}

// Keys lists every key with the placeholders its message uses, for tests.
func (c *Catalog) Keys() map[string][]string {
	keys := make(map[string][]string, len(c.messages))
	for key, message := range c.messages {
		names := []string{}
		for _, match := range placeholder.FindAllStringSubmatch(message, -1) {
			names = append(names, match[1])
		}
		keys[key] = names
	}
	return keys
}
