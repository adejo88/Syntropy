package authula

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSessionOutagePatchMatchesLab(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	lab := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "..", "labs", "authula-proof", "patches", "v1.51.0-session-and-outage.patch")
	got, err := os.ReadFile("v1.51.0-session-and-outage.patch")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(lab)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("the API patch and the lab patch differ")
	}
}
