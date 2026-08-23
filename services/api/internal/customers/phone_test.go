package customers

import "testing"

func TestNormalizePhone(t *testing.T) {
	cases := map[string]string{
		"08031234567":    "08031234567",
		"2348031234567":  "08031234567",
		"+2348031234567": "08031234567",
		"8031234567":     "08031234567",
		"":               "",
		"bad":            "",
	}
	for in, want := range cases {
		if got := NormalizePhone(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestNormalizePhoneRejectsShort(t *testing.T) {
	if NormalizePhone("0803") != "" {
		t.Fatal("short must be empty")
	}
}
