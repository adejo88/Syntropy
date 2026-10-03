package agents

import (
	"crypto/rand"
	"encoding/json"
	"math"
	"strings"
	"unicode"

	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

const (
	// 32 symbols: A-Z without I/O, digits without 0/1. log2(32) = 5 bits/char.
	charsetCrockford        = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	charsetAlphanumericFull = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	charsetLettersFull      = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	charsetDigitsFull       = "0123456789"
)

// CodeFormat controls random voucher generation for a batch.
type CodeFormat struct {
	Length  int    `json:"length"`
	Charset string `json:"charset"`
	Casing  string `json:"casing"`
	Prefix  string `json:"prefix"`
	Group   bool   `json:"group"`
}

// DefaultCodeFormat matches historical 10-char Crockford grouped codes.
func DefaultCodeFormat() CodeFormat {
	return CodeFormat{
		Length:  10,
		Charset: "crockford",
		Casing:  "upper",
		Group:   true,
	}
}

// ParseCodeFormat applies defaults and clamps.
func ParseCodeFormat(raw map[string]any) (CodeFormat, error) {
	f := DefaultCodeFormat()
	if raw == nil {
		return f, nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return f, err
	}
	var in CodeFormat
	if err := json.Unmarshal(b, &in); err != nil {
		return f, err
	}
	if _, ok := raw["group"]; !ok {
		in.Group = true
	} else if g, ok := raw["group"].(bool); ok {
		in.Group = g
	}
	return NormalizeCodeFormat(in), nil
}

// NormalizeCodeFormat clamps length and charset.
func NormalizeCodeFormat(f CodeFormat) CodeFormat {
	if f.Length == 0 {
		f.Length = 10
	}
	switch strings.ToLower(strings.TrimSpace(f.Charset)) {
	case "digits", "letters", "alphanumeric", "crockford":
		f.Charset = strings.ToLower(strings.TrimSpace(f.Charset))
	default:
		f.Charset = "crockford"
	}
	if strings.ToLower(f.Casing) == "lower" {
		f.Casing = "lower"
	} else {
		f.Casing = "upper"
	}
	f.Prefix = radiuswriter.NormalizeVoucherCode(f.Prefix)
	if len(f.Prefix) > 6 {
		f.Prefix = f.Prefix[:6]
	}
	// The charset decides the shortest legal body, so clamp after it is known:
	// 6 digits is 19.9 bits, under the floor, while 6 of any other set clears it.
	if min := minCodeLength(len(f.alphabet())); f.Length < min {
		f.Length = min
	}
	if f.Length < 6 {
		f.Length = 6
	}
	if f.Length > 16 {
		f.Length = 16
	}
	return f
}

// minCodeLength returns the shortest random body whose keyspace clears the
// 20-bit minimum NIST SP 800-63B §5.1.2.1 puts on look-up secrets. A voucher
// code is the only thing standing between a stranger and a paid entitlement,
// and 2^20 guesses over a network endpoint is not a barrier. The prefix is
// operator-chosen and public, so it contributes no entropy here.
func minCodeLength(alphabetSize int) int {
	const need = float64(1 << 20)
	for n := 1; n <= 16; n++ {
		if math.Pow(float64(alphabetSize), float64(n)) >= need {
			return n
		}
	}
	return 16
}

func (f CodeFormat) alphabet() string {
	switch f.Charset {
	case "digits":
		return charsetDigitsFull
	case "letters":
		return charsetLettersFull
	case "alphanumeric":
		return charsetAlphanumericFull
	default:
		return charsetCrockford
	}
}

// Generate returns a display code (optional grouping + casing). Hash the normalized form.
func (f CodeFormat) Generate() (string, error) {
	f = NormalizeCodeFormat(f)
	alpha := f.alphabet()
	idx, err := randomAlphabetIndexes(len(alpha), f.Length)
	if err != nil {
		return "", err
	}
	body := make([]byte, len(idx))
	for i, n := range idx {
		body[i] = alpha[n]
	}
	plain := f.Prefix + string(body)
	norm := radiuswriter.NormalizeVoucherCode(plain)
	display := norm
	if f.Group {
		display = radiuswriter.GroupVoucherCode(norm)
	}
	if f.Casing == "lower" {
		display = strings.ToLower(display)
	}
	return display, nil
}

// randomAlphabetIndexes returns n uniform indexes into an alphabet of the given
// size. AAA-06: `byte % size` is biased whenever 256 is not a multiple of size
// -- digits (10), letters (26) and alphanumeric (36) all re-map a handful of
// high bytes onto the first symbols. Discarding those bytes makes every
// accepted byte exactly one of floor(256/size) full passes over the alphabet.
// keep is an int, not a byte: for the 32-symbol Crockford set 256 % 32 == 0 and
// byte(256) wraps to 0, which would reject every byte and spin forever.
func randomAlphabetIndexes(size, n int) ([]byte, error) {
	keep := 256 - 256%size
	out := make([]byte, 0, n)
	var buf [128]byte
	for len(out) < n {
		if _, err := rand.Read(buf[:]); err != nil {
			return nil, err
		}
		for _, b := range buf {
			if int(b) >= keep {
				continue
			}
			out = append(out, b%byte(size))
			if len(out) == n {
				break
			}
		}
	}
	return out, nil
}

// CodeHint masks the middle of a display code.
func CodeHint(display string) string {
	compact := strings.Map(func(r rune) rune {
		if r == '-' || unicode.IsSpace(r) {
			return -1
		}
		return r
	}, display)
	n := len(compact)
	if n == 0 {
		return "****"
	}
	if n <= 4 {
		return compact[:1] + "****" + compact[n-1:]
	}
	if n <= 6 {
		return compact[:2] + "****" + compact[n-2:]
	}
	return compact[:3] + "****" + compact[n-2:]
}
