package fleet

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Bare /interface wireless commands abort import on wifi-package RouterOS
// (L009 7.21.5: "expected end of command"). Every one must sit inside :parse.
func TestNoBareLegacyWirelessCommands(t *testing.T) {
	files, _ := filepath.Glob("testdata/golden/*.rsc")
	if len(files) == 0 {
		t.Fatal("no golden renders")
	}
	bare := regexp.MustCompile(`(^|[{;]\s*)/interface wireless`)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range regexp.MustCompile("\n").Split(string(data), -1) {
			if bare.MatchString(line) {
				t.Errorf("%s:%d bare legacy wireless command: %s", f, i+1, line)
			}
		}
	}
}
