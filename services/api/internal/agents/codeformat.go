package agents

import (
	"crypto/rand"
	"encoding/json"
	"strings"
	"unicode"

	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

const (
	charsetCrockford        = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	charsetAlphanumeric     = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	charsetLetters          = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	charsetDigits           = "23456789"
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
	if f.Length < 6 {
		f.Length = 6
	}
	if f.Length > 16 {
		f.Length = 16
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
	return f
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
	body := make([]byte, f.Length)
	if _, err := rand.Read(body); err != nil {
		return "", err
	}
	for i := range body {
		body[i] = alpha[int(body[i])%len(alpha)]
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
