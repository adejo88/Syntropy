package customeraccounts

import "testing"

func TestPasswordsAndPhones(t *testing.T) {
	for _, p := range []string{"short", "               ", "passwordpassword", "aaaaaaaaaaaaaaaa", "123456789012345"} {
		if _, err := hashPassword(p); err == nil {
			t.Fatalf("accepted weak password %q", p)
		}
	}
	hash, err := hashPassword("my long cafe\u0301 password")
	if err != nil {
		t.Fatal(err)
	}
	if !verifyPassword("my long café password", hash) || verifyPassword("my wrong café password", hash) {
		t.Fatal("NFC verification failed")
	}
	if verifyPassword("whatever", "$argon2id$v=19$m=999999999,t=2,p=1$a$b") {
		t.Fatal("accepted malicious parameters")
	}
	for in, want := range map[string]string{"+234 (801) 234-5678": "08012345678", "8012345678": "08012345678", "08012345678": "08012345678", "٠٨٠١٢٣٤٥٦٧٨": "", "abc08012345678": ""} {
		if got := normalizePhone(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
