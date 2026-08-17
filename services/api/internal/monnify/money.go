package monnify

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ParseNairaToKobo converts a Monnify amount (naira) to integer kobo.
// Accepts JSON number or decimal string so we never rely on binary float.
func ParseNairaToKobo(raw json.RawMessage) (int64, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, fmt.Errorf("monnify amount missing")
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var quoted string
		if err := json.Unmarshal(raw, &quoted); err != nil {
			return 0, fmt.Errorf("monnify amount: %w", err)
		}
		s = strings.TrimSpace(quoted)
	}
	return ParseNairaString(s)
}

// ParseNairaString parses "1500.00" / "10.5" as kobo.
func ParseNairaString(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("monnify amount empty")
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	whole, frac, ok := strings.Cut(s, ".")
	if !ok {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("monnify amount: %w", err)
		}
		if neg {
			n = -n
		}
		if n > math.MaxInt64/100 || n < math.MinInt64/100 {
			return 0, fmt.Errorf("monnify amount overflow")
		}
		return n * 100, nil
	}
	if whole == "" {
		whole = "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("monnify amount: %w", err)
	}
	// Keep at most 2 fractional digits; extra digits are hundredths rounding.
	digits := frac
	if len(digits) > 2 {
		digits = frac[:2]
		if frac[2] >= '5' {
			// carry into the last kept digit via integer add after scale
		} else {
			frac = digits
		}
	}
	for len(digits) < 2 {
		digits += "0"
	}
	if len(digits) > 2 {
		digits = digits[:2]
	}
	f, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("monnify amount fraction: %w", err)
	}
	if len(frac) > 2 && frac[2] >= '5' {
		f++
		if f >= 100 {
			w++
			f = 0
		}
	}
	if w > (math.MaxInt64-f)/100 {
		return 0, fmt.Errorf("monnify amount overflow")
	}
	kobo := w*100 + f
	if neg {
		kobo = -kobo
	}
	return kobo, nil
}

// NairaToKobo converts a naira float. Prefer ParseNairaString for wire data.
func NairaToKobo(naira float64) int64 {
	return int64(math.Round(naira * 100))
}
