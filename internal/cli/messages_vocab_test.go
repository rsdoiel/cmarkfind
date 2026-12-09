package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Messages and JSON keys use the words of DR-0021 to DR-0023.

func TestUnknownSetMessageSaysIndexSet(t *testing.T) {
	db := filled(t)
	r := do(t, onFile, db, "list", "no-such-site.example")
	if r.code != 66 || !strings.Contains(r.errOut, "no such index set") || strings.Contains(r.errOut, "corpus") {
		t.Errorf("%+v", r)
	}
}

func TestADifferentFolderUnderAnIndexSetNameSaysDelete(t *testing.T) {
	db := filepath.Join(t.TempDir(), "c.db")
	a, b := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(a, "n.md"), []byte("# A\n"), 0o644)
	os.WriteFile(filepath.Join(b, "n.md"), []byte("# B\n"), 0o644)
	if r := do(t, onFile, db, "indexer", "build", "-name", "notes", a); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	r := do(t, onFile, db, "indexer", "build", "-name", "notes", b)
	if r.code != 2 || !strings.Contains(r.errOut, "delete it first") || strings.Contains(r.errOut, "forget") || strings.Contains(r.errOut, "corpus") {
		t.Errorf("%+v", r)
	}
}

func TestDeleteJSONSaysDeleted(t *testing.T) {
	db := filled(t)
	r := do(t, onFile, db, "-json", "indexer", "delete", "-dry-run", setNames(t, db)[0])
	j := parseJSON(t, r.out)
	if _, ok := j["deleted"]; !ok || j["forgotten"] != nil {
		t.Errorf("%+v", r)
	}
}

func TestSearchCountIsSingularForOnePage(t *testing.T) {
	db := filepath.Join(t.TempDir(), "c.db")
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "n.md"), []byte("# Note\n\notters\n"), 0o644)
	if r := do(t, onFile, db, "indexer", "build", "-name", "notes", dir); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	r := do(t, onFile, db, "search", "otters")
	if !strings.Contains(r.errOut, "1 hit, searched 1 page") || strings.Contains(r.errOut, "1 pages") {
		t.Errorf("%+v", r)
	}
}

func TestNameWithASiteURLSaysWhyInIndexSetWords(t *testing.T) {
	dir := t.TempDir()
	r := do(t, onFile, filepath.Join(t.TempDir(), "c.db"), "indexer", "build", "-name", "notes", dir, "https://example.org/")
	if r.code != 2 || !strings.Contains(r.errOut, "has no published address") || strings.Contains(r.errOut, "collection") {
		t.Errorf("%+v", r)
	}
}
