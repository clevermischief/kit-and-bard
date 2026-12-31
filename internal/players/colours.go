package players

// ValidShellColour accepts palette identifiers, never arbitrary CSS or URLs.
// Empty is accepted for older clients and normalized to white.
func ValidShellColour(colour string) bool {
	switch colour {
	case "", "sage", "blue", "orange", "purple", "pink", "red", "green", "yellow", "white", "charcoal":
		return true
	default:
		return false
	}
}

func ShellColour(colour string) string {
	if colour == "" {
		return "white"
	}
	return colour
}
