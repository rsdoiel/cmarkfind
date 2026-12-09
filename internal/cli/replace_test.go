package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// replace deletes nothing until the new copy is whole, and fetches only what
// the held copy lacks.

// downloaded is a published site and a corpus that holds its index set.
func downloaded(t *testing.T, verb string) (*site, string) {
	t.Helper()
	s := publish(t, buildPublished(t, 1))
	db := newDB(t)
	if r := do(t, onFile, db, "indexer", verb, s.root()); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	return s, db
}

// indexFile is a file of the set's index other than the manifest.
func indexFile(t *testing.T, dir string) string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, "w", "*"))
	if err != nil || len(m) == 0 {
		t.Fatalf("no word chunk in %s: %v", dir, err)
	}
	return m[0]
}

func beside(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(filepath.Dir(dir))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	return out
}

func TestReplaceOfAnUnchangedDownloadAsksForTheManifestOnce(t *testing.T) {
	s, db := downloaded(t, "download")
	before := len(s.asked())
	if r := do(t, onFile, db, "indexer", "replace", s.setName()); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := s.asked()[before:]; !slices.Equal(got, []string{"/robots.txt", "/cmarkfind/manifest.json"}) {
		t.Errorf("asked %q", got)
	}
}

func TestReplaceRepairsADamagedDownloadWithOneFile(t *testing.T) {
	s, db := downloaded(t, "download")
	f := indexFile(t, setIndexDir(t, db, s.setName()))
	os.WriteFile(f, []byte("damaged"), 0o644)
	before := len(s.asked())
	if r := do(t, onFile, db, "indexer", "replace", s.setName()); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := s.asked()[before:]; len(got) != 3 || got[2] != "/cmarkfind/w/"+filepath.Base(f) {
		t.Errorf("asked %q", got)
	}
	if r := do(t, onFile, db, "search", "tomatoes"); r.code != 0 {
		t.Errorf("%+v", r)
	}
}

func TestAFailedReplaceKeepsTheIndexSetAndDeleteRemovesWhatWasKept(t *testing.T) {
	for _, verb := range []string{"download", "reference"} {
		s, db := downloaded(t, verb)
		dir := setIndexDir(t, db, s.setName())
		s.set(buildPublished(t, 2))
		if verb == "download" {
			word := filepath.Base(indexFile(t, s.dir))
			s.put("/cmarkfind/w/"+word, "lies")
		} else {
			s.put("/cmarkfind/manifest.json", "not a manifest")
		}
		if r := do(t, onFile, db, "indexer", "replace", s.setName()); r.code != 65 {
			t.Fatalf("%s: %+v", verb, r)
		}
		if got := sourceOf(t, db, s.setName()); got == "" {
			t.Fatalf("%s: the index set was lost", verb)
		}
		r := do(t, onFile, db, "list", "-json")
		if !strings.Contains(r.out, s.setName()) {
			t.Errorf("%s: %s", verb, r.out)
		}
		if _, err := os.Stat(filepath.Join(dir, "source.json")); err != nil {
			t.Errorf("%s: %v", verb, err)
		}
		if r := do(t, onFile, db, "indexer", "delete", s.setName()); r.code != 0 {
			t.Fatalf("%s: %+v", verb, r)
		}
		if left := beside(t, dir); len(left) != 0 {
			t.Errorf("%s: left after delete: %q", verb, left)
		}
	}
}

func TestAReplaceOfANamedFolderThatIsGoneKeepsTheIndexSet(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "notes")
	os.MkdirAll(folder, 0o755)
	os.WriteFile(filepath.Join(folder, "a.md"), []byte("# Otters\n\nThe otter swims.\n"), 0o644)
	db := dbPath(t)
	if r := do(t, onFile, db, "indexer", "build", "-name", "notes", folder); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	name := setNames(t, db)[0]
	os.Rename(folder, folder+".moved")
	if r := do(t, onFile, db, "indexer", "replace", name); r.code == 0 {
		t.Fatalf("%+v", r)
	}
	if r := do(t, onFile, db, "search", "otter"); r.code != 0 {
		t.Errorf("the index set was lost: %+v", r)
	}
}

func TestReplaceBuildsADamagedWebSetAgain(t *testing.T) {
	srv := webSite(t)
	db := dbPath(t)
	if r := do(t, onFile, db, "indexer", "build", srv.URL); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	name := setNames(t, db)[0]
	m, _ := filepath.Glob(filepath.Join(setIndexDir(t, db, name), "w", "*"))
	for _, f := range m {
		os.Remove(f)
	}
	if r := do(t, onFile, db, "indexer", "replace", name); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := do(t, onFile, db, "search", "badgers"); r.code != 0 {
		t.Errorf("%+v", r)
	}
}
