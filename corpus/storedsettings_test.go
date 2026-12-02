package corpus_test

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/rsdoiel/cmarkfind/corpus"
)

// PL-0006 slice 3 (DR-0025): discover reads the stored fetch settings without
// creating, upgrading or writing the index file.

func names(t *testing.T, dir string) (out []string) {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func TestStoredFetchSettingsOfAMissingFileAreTheDefaultsAndNoFileIsMade(t *testing.T) {
	dir := t.TempDir()
	s, stored, err := corpus.ReadStoredFetchSettings(context.Background(), filepath.Join(dir, "sub", "x.db"))
	if err != nil || !s.Robots || s.UserAgent != "" || len(stored) != 0 {
		t.Fatalf("%+v %v %v", s, stored, err)
	}
	if n := names(t, dir); len(n) != 0 {
		t.Errorf("made %q", n)
	}
}

func TestStoredFetchSettingsAreRead(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "a ?#%.db")
	db, err := corpus.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.WriteFetchSetting(ctx, "robots", "off"); err != nil {
		t.Fatal(err)
	}
	if err := db.WriteFetchSetting(ctx, "user-agent", "me/1"); err != nil {
		t.Fatal(err)
	}
	// while the file is open its latest writes are in the write-ahead log
	s, stored, err := corpus.ReadStoredFetchSettings(ctx, path)
	if err != nil || s.Robots || s.UserAgent != "me/1" || !stored["robots"] {
		t.Errorf("open file: %+v %v %v", s, stored, err)
	}
	db.Close()
	before := names(t, filepath.Dir(path))
	s, _, err = corpus.ReadStoredFetchSettings(ctx, path)
	if err != nil || s.Robots || s.UserAgent != "me/1" {
		t.Errorf("closed file: %+v %v", s, err)
	}
	if after := names(t, filepath.Dir(path)); len(after) != len(before) {
		t.Errorf("files %q, were %q", after, before)
	}
}

func TestStoredFetchSettingsLeaveAnOlderSchemaFileByteForByte(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`PRAGMA journal_mode=WAL`,
		`CREATE TABLE meta(key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE pages(url TEXT)`,
		`INSERT INTO pages VALUES ('https://example.org/a.md')`,
		`INSERT INTO meta VALUES ('schema_version', '8'), ('fetch_robots', 'off')`,
	} {
		if _, err := raw.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	raw.Close()
	before, _ := os.ReadFile(path)
	s, _, err := corpus.ReadStoredFetchSettings(context.Background(), path)
	if err != nil || s.Robots {
		t.Fatalf("%+v %v", s, err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Error("the file changed")
	}
	if n := names(t, filepath.Dir(path)); len(n) != 1 {
		t.Errorf("files %q", n)
	}
}

func TestStoredFetchSettingsOfAFileThatIsNotAnIndexAreAnError(t *testing.T) {
	for name, content := range map[string]string{"empty": "", "text": "this is not a database, however long it is made to look: 0123456789 0123456789 0123456789 0123456789"} {
		path := filepath.Join(t.TempDir(), name)
		os.WriteFile(path, []byte(content), 0o644)
		s, _, err := corpus.ReadStoredFetchSettings(context.Background(), path)
		if err == nil || !s.Robots {
			t.Errorf("%s: %+v %v", name, s, err)
		}
		if b, _ := os.ReadFile(path); string(b) != content {
			t.Errorf("%s changed", name)
		}
	}
}
