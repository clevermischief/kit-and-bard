package auth

import "testing"

func TestAccessModesAndLegacyAlias(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"", ModeNone}, {ModeNone, ModeNone}, {ModeAdmin, ModeAdmin}, {"local", ModeAdmin},
	} {
		mode, err := NormalizeMode(tc.raw)
		if err != nil || mode != tc.want {
			t.Errorf("mode %q = %q: %v", tc.raw, mode, err)
		}
	}
	for _, raw := range []string{"member", "public", "off", "ADMIN"} {
		if _, err := NormalizeMode(raw); err == nil {
			t.Errorf("invalid mode %q silently accepted", raw)
		}
	}
}
