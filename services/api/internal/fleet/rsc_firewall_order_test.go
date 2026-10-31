package fleet

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Golden renders: every prerequisite accept is added before the guarded
// terminal drop, the drop is guarded, and the rollback strips it explicitly.
func TestGoldenFinalDropOrderingAndRollback(t *testing.T) {
	files, _ := filepath.Glob("testdata/golden/*.rsc")
	checked := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		rsc := string(data)
		dropAdd := strings.Index(rsc, "add chain=input action=drop comment=syntropy-input-final-drop")
		if dropAdd < 0 {
			continue
		}
		checked++
		prev := -1
		for _, c := range finalDropPrereqs {
			i := strings.Index(rsc, "comment="+c+" }")
			if i < 0 {
				t.Errorf("%s: accept %s not added", f, c)
				continue
			}
			if i > dropAdd {
				t.Errorf("%s: %s added after the terminal drop", f, c)
			}
			if c != "syntropy-input-est" && i < prev {
				t.Errorf("%s: %s out of order", f, c)
			}
			prev = i
		}
		if strings.Count(rsc, "add chain=input action=drop comment=syntropy-input-final-drop") != 1 {
			t.Errorf("%s: terminal drop must be added exactly once", f)
		}
		line := rsc[strings.LastIndex(rsc[:dropAdd], "\n")+1 : dropAdd]
		for _, want := range []string{"$synRolledBack = true", `comment="syntropy-input-est"`, `comment="syntropy-mgmt-wg"`} {
			if !strings.Contains(line, want) {
				t.Errorf("%s: terminal drop not guarded by %s", f, want)
			}
		}
		rb := strings.Index(rsc, "/system scheduler add name=syntropy-rollback")
		if rb < 0 || rb > dropAdd {
			t.Errorf("%s: rollback must be armed before the terminal drop", f)
		} else {
			ev := rsc[rb : rb+strings.Index(rsc[rb:], "\n")]
			if !strings.Contains(ev, "set synRolledBack true") || !strings.Contains(ev, `comment=\"syntropy-input-final-drop\"`) {
				t.Errorf("%s: rollback must flag and strip the terminal drop: %s", f, ev)
			}
		}
		if strings.Contains(rsc, "lab-accept") {
			t.Errorf("%s: script must not touch operator lab-accept-* rules", f)
		}
	}
	if checked == 0 {
		t.Fatal("no golden render contains the terminal drop")
	}
}
