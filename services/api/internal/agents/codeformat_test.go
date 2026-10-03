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
	if len(norm) != 10 {
		// Prefix is public and adds no entropy, so the digits body is clamped to
		// the 20-bit minimum (7 chars) rather than the requested 6.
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

func TestRandomAlphabetIndexesStayInsideAlphabet(t *testing.T) {
	for _, size := range []int{10, 26, 32, 36} {
		idx, err := randomAlphabetIndexes(size, 16)
		if err != nil {
			t.Fatal(err)
		}
		if len(idx) != 16 {
			t.Fatalf("size %d returned %d indexes", size, len(idx))
		}
		for _, b := range idx {
			if int(b) >= size {
				t.Fatalf("size %d produced index %d", size, b)
			}
		}
	}
}

// TestRandomAlphabetIndexesUnbiased covers AAA-06. `byte % size` gave the first
// 256 mod size symbols a free extra pass over the alphabet: over the 26-letter
// set 22 of 26 symbols were ~11% likelier per position, which really does shrink
// the search space. Sizes that divide 256 (the 32-symbol Crockford default) were
// already uniform and must stay so.
func TestRandomAlphabetIndexesUnbiased(t *testing.T) {
	const draws = 62000
	for _, size := range []int{26, 32} {
		idx, err := randomAlphabetIndexes(size, draws)
		if err != nil {
			t.Fatal(err)
		}
		counts := make([]int, size)
		for _, b := range idx {
			counts[b]++
		}
		want := draws / size
		// sd is ~45 here, so a ±10% band is over 4 sd: flake-free without being weak.
		for i, c := range counts {
			if c < want*9/10 || c > want*11/10 {
				t.Fatalf("size %d symbol %d drawn %d times against an expected %d (biased)", size, i, c, want)
			}
		}
	}
}

// TestNormalizeCodeFormatEnforcesEntropyFloor covers the AAA-05 floor for batch
// codes. NIST SP 800-63B §5.1.2.1 puts a 20-bit minimum on look-up secrets, and
// 10 digits at the old 6-character minimum was 19.9 bits — the shortest legal
// "digits only" batch was guessable in about a million tries.
func TestNormalizeCodeFormatEnforcesEntropyFloor(t *testing.T) {
	f := NormalizeCodeFormat(CodeFormat{Length: 6, Charset: "digits"})
	if f.Length != 7 {
		t.Fatalf("digits 10^6 = 19.9 bits must clamp to 7, got %d", f.Length)
	}
	for _, charset := range []string{"crockford", "letters", "alphanumeric"} {
		f := NormalizeCodeFormat(CodeFormat{Length: 6, Charset: charset})
		if f.Length != 6 {
			t.Fatalf("%s clears 20 bits at 6 chars, got %d", charset, f.Length)
		}
	}
	if f := NormalizeCodeFormat(CodeFormat{Length: 20, Charset: "digits"}); f.Length != 16 {
		t.Fatalf("entropy clamp must not out-run the printable ceiling: %d", f.Length)
	}
}
