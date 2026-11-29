package identity

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

const (
	authulaModule = "github.com/Authula/authula"
	localImport   = "github.com/salanium/syntropy/services/api/internal/identity/local"
	authulaImport = "github.com/salanium/syntropy/services/api/internal/identity/authula"
	authImport    = "github.com/salanium/syntropy/services/api/internal/auth"
)

// TestImports fences the identity seam. Test files may construct the local
// adapter: package auth cannot import it (that package imports this one), and
// the handler and middleware tests have to build the same provider cmd/api uses.
func TestImports(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(mod)
	if !strings.Contains(text, "go 1.27.4") {
		t.Fatal("services/api go version is not 1.27.4")
	}
	if !strings.Contains(text, authulaModule) {
		t.Fatal("services/api/go.mod does not require Authula")
	}
	if !strings.Contains(text, "replace github.com/Authula/authula => ./third_party/authula") {
		t.Fatal("Authula replace is not the patched tree")
	}

	var violations []string
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			switch d.Name() {
			case "vendor", ".git", "testdata", "third_party":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range parsed.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if msg := forbidden(rel, p); msg != "" {
				violations = append(violations, rel+": "+msg)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) > 0 {
		t.Fatalf("forbidden imports:\n%s", strings.Join(violations, "\n"))
	}
}

func forbidden(rel, imp string) string {
	testFile := strings.HasSuffix(rel, "_test.go")
	switch {
	case imp == authulaModule || strings.HasPrefix(imp, authulaModule+"/"):
		if !strings.HasPrefix(rel, "internal/identity/authula/") {
			return "imports " + authulaModule
		}
	case imp == localImport || strings.HasPrefix(imp, localImport+"/"):
		if testFile {
			return ""
		}
		if !strings.HasPrefix(rel, "cmd/api/") && !strings.HasPrefix(rel, "internal/identity/local/") {
			return "imports the local adapter"
		}
	case imp == authulaImport || strings.HasPrefix(imp, authulaImport+"/"):
		if strings.HasPrefix(rel, "internal/identity/authula/") || strings.HasPrefix(rel, "cmd/api/") {
			return ""
		}
		return "imports the authula adapter"
	case imp == authImport || strings.HasPrefix(imp, authImport+"/"):
		if strings.HasPrefix(rel, "internal/identity/") && !strings.HasPrefix(rel, "internal/identity/local/") && !strings.HasPrefix(rel, "internal/identity/authula/") {
			return "identity package imports auth"
		}
	}
	return ""
}
