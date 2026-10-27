package fleet

// LegacyCaptiveSlug is the slug HotspotLoginHTML uses when a fetch URL omitted
// the router's portal slug. Captive browsers then open /p/main.
const LegacyCaptiveSlug = "main"

// SoleRouterSlug is the one active portal to use when the requested slug is the
// captive default and it does not match a router. A router that is actually
// named "main" is left alone. More than one active router is not guessed.
func SoleRouterSlug(requested string, matched bool, active int, onlySlug string) (string, bool) {
	onlySlug = trimSlug(onlySlug)
	if matched || requested != LegacyCaptiveSlug || active != 1 || onlySlug == "" || onlySlug == requested {
		return "", false
	}
	return onlySlug, true
}

func trimSlug(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\n' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}
