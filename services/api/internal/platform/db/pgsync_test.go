package db

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestPGSyncB64MatchesScript(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "..")
	script, err := os.ReadFile(filepath.Join(root, "deploy/compose/pg-sync-roles.sh"))
	if err != nil {
		t.Fatal(err)
	}
	openshipRaw, err := os.ReadFile(filepath.Join(root, "openship.json"))
	if err != nil {
		t.Fatal(err)
	}
	var openship struct {
		Services []struct {
			Name     string `json:"name"`
			Env      map[string]string
			Advanced struct {
				Files []struct {
					Path    string `json:"path"`
					Content string `json:"content"`
				} `json:"files"`
			} `json:"advanced"`
		} `json:"services"`
	}
	if err := json.Unmarshal(openshipRaw, &openship); err != nil {
		t.Fatal(err)
	}
	var b64, content string
	for _, svc := range openship.Services {
		if svc.Name != "postgres-roles" {
			continue
		}
		b64 = svc.Env["PG_SYNC_B64"]
		for _, f := range svc.Advanced.Files {
			if f.Path == "/pg-sync-roles.sh" {
				content = f.Content
			}
		}
	}
	yml, err := os.ReadFile(filepath.Join(root, "deploy/compose/docker-compose.openship.yml"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`PG_SYNC_B64:\s*"([A-Za-z0-9+/=]+)"`).FindSubmatch(yml)
	ymlB64 := ""
	if m != nil {
		ymlB64 = string(m[1])
	}
	fromJSON, errJSON := base64.StdEncoding.DecodeString(b64)
	fromYML, errYML := base64.StdEncoding.DecodeString(ymlB64)
	if errJSON != nil || errYML != nil || string(fromJSON) != string(script) || string(fromYML) != string(script) || content != string(script) {
		t.Fatalf("pg-sync copies differ: file %d json %d yml %d content %d", len(script), len(fromJSON), len(fromYML), len(content))
	}
}
