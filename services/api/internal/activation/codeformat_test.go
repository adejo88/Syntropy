package activation

import (
	"strings"
	"testing"
)

func TestGenerateFormat(t *testing.T) {
	seen := map[string]struct{}{}
	for i := 0; i < 200; i++ {
		code, err := Generate()
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		if !strings.HasPrefix(code, Prefix+"-") {
			t.Fatalf("missing prefix: %q", code)
		}
		parts := strings.Split(code, "-")
		if len(parts) != 5 {
			t.Fatalf("want 5 groups, got %d: %q", len(parts), code)
		}
		for _, p := range parts[1:] {
			if len(p) != 5 {
				t.Fatalf("group length %d in %q", len(p), code)
			}
			for _, r := range p {
				if !strings.ContainsRune(bodyChars, r) {
					t.Fatalf("symbol %q outside alphabet in %q", r, code)
				}
			}
		}
		if _, dup := seen[code]; dup {
			t.Fatalf("duplicate code %q in 200 draws", code)
		}
		seen[code] = struct{}{}
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"SYA-ABCDE-FGHIJ-KLMNP-QRSTU":  "SYAABCDEFGHIJKLMNPQRSTU",
		"sya-abcde-fghij-klmnp-qrstu":  "SYAABCDEFGHIJKLMNPQRSTU",
		" sya abcde fghij klmnp qrstu": "SYAABCDEFGHIJKLMNPQRSTU",
		"SYAABCDEFGHJKLMNPQRSTU":       "SYAABCDEFGHJKLMNPQRSTU",
		"":                             "",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Fatalf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Normalize("sya-abcde-fghij-klmnp-qrstu"); got != Normalize("SYA-ABCDE-FGHIJ-KLMNP-QRSTU") {
		t.Fatal("case variants must normalize to the same form")
	}
}

func TestHintMasksMiddle(t *testing.T) {
	code := "SYA-ABCDE-FGHIJ-KLMNP-QRSTU"
	h := Hint(code)
	if strings.Contains(h, "FGHIJ") {
		t.Fatalf("hint leaks body: %q", h)
	}
	if !strings.HasPrefix(h, "SYAABC") {
		t.Fatalf("hint should keep prefix: %q", h)
	}
	if Hint("") != "****" {
		t.Fatal("empty hint sentinel")
	}
}
