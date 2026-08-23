package agents

import (
	"strings"
	"testing"
	"unicode"

	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

func TestDefaultCodeFormat(t *testing.T) {
	f := DefaultCodeFormat()
	if f.Length != 10 || f.Charset != "crockford" || f.Casing != "upper" || !f.Group {
		t.Fatalf("defaults: %+v", f)
	}
}

func TestGenerateCodeCrockfordLength(t *testing.T) {
	f := DefaultCodeFormat()
	code, err := f.Generate()
	if err != nil {
		t.Fatal(err)
	}
	norm := radiuswriter.NormalizeVoucherCode(code)
	if len(norm) != 10 {
		t.Fatalf("normalized length %d code=%s", len(norm), code)
	}
	if !strings.Contains(code, "-") {
		t.Fatalf("grouped default should contain dash: %s", code)
	}
	const crockford = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	for _, r := range norm {
		if !strings.ContainsRune(crockford, r) {
			t.Fatalf("non-crockford rune %c in %s", r, code)
		}
	}
}

func TestGenerateCodeDigitsPrefix(t *testing.T) {
	f := CodeFormat{Length: 6, Charset: "digits", Casing: "upper", Prefix: "VIP", Group: false}
	code, err := f.Generate()
	if err != nil {
		t.Fatal(err)
	}
	norm := radiuswriter.NormalizeVoucherCode(code)
	if !strings.HasPrefix(norm, "VIP") {
		t.Fatalf("prefix: %s", code)
	}
	if len(norm) != 9 {
		t.Fatalf("prefix+length: %s (%d)", norm, len(norm))
	}
	for _, r := range norm[3:] {
		if r < '0' || r > '9' {
			t.Fatalf("body must be digits: %s", code)
		}
	}
}

func TestGenerateCodeLowerCasingDisplay(t *testing.T) {
	f := CodeFormat{Length: 8, Charset: "letters", Casing: "lower", Group: true}
	code, err := f.Generate()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range code {
		if unicode.IsLetter(r) && !unicode.IsLower(r) {
			t.Fatalf("expected lower letters: %s", code)
		}
	}
	if radiuswriter.NormalizeVoucherCode(code) == "" {
		t.Fatal("must still normalize")
	}
}

func TestCodeHintMasksMiddle(t *testing.T) {
	if got := CodeHint("Z629N-5KQUM"); got != "Z62****UM" {
		t.Fatalf("got %s", got)
	}
	if got := CodeHint("AB12"); got != "AB****12" && got != "A****2" {
		if !strings.Contains(got, "*") {
			t.Fatalf("short hint must still mask: %s", got)
		}
	}
}

func TestParseCodeFormatClamps(t *testing.T) {
	f, err := ParseCodeFormat(map[string]any{"length": float64(3), "charset": "emoji"})
	if err != nil {
		t.Fatal(err)
	}
	if f.Length != 6 {
		t.Fatalf("min length 6, got %d", f.Length)
	}
	if f.Charset != "crockford" {
		t.Fatalf("unknown charset falls back, got %s", f.Charset)
	}
}
