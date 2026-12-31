package cardhistory

import (
	"net/url"
	"strings"
)

// Exclude delivery credentials and playback/account bookkeeping from the edition.
// The non-playable content endpoint supplies durable media references.
func cleanMetadata(v any) {
	switch m := v.(type) {
	case map[string]any:
		for k, val := range m {
			switch strings.ToLower(k) {
			case "accesstoken", "refreshtoken", "authorization", "sharelinkurl", "creatoremail", "playableurl", "signedurl", "audiourl", "lastplayedat", "lastplayed":
				delete(m, k)
				continue
			}
			if s, ok := val.(string); ok && isAddressField(k) && transientAddress(s) {
				delete(m, k)
				continue
			}
			cleanMetadata(val)
		}
	case []any:
		for _, val := range m {
			cleanMetadata(val)
		}
	}
}

func transientAddress(s string) bool {
	if strings.HasPrefix(strings.ToLower(s), "data:") {
		return true
	}
	if !strings.HasPrefix(s, "https://") && !strings.HasPrefix(s, "http://") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	for k := range u.Query() {
		switch strings.ToLower(k) {
		case "x-amz-signature", "x-amz-credential", "x-goog-signature", "key-pair-id":
			return true
		}
	}
	return false
}

func isAddressField(key string) bool {
	k := strings.ToLower(key)
	return strings.Contains(k, "url") || strings.HasPrefix(k, "image") || strings.HasPrefix(k, "icon") || k == "src" || k == "href"
}
