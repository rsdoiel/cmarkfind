package corpus

import (
	"database/sql"
	"strconv"
	"testing"
)

// PL-0003 slice 4: schema 9 has no table of pages and none of the state that
// only existed because pages were stored (DR-0022 item 5).
func TestANewFileHasNoPageTables(t *testing.T) {
	_, path := open(t)
	if SchemaVersion != 9 {
		t.Errorf("SchemaVersion = %d, want 9", SchemaVersion)
	}
	tb := tables(t, path)
	for _, gone := range []string{"pages", "excluded", "attempts", "sites", "pins", "tags"} {
		if tb[gone] {
			t.Errorf("a new file has a %s table", gone)
		}
	}
	for _, kept := range []string{"meta", "sets", "collections"} {
		if !tb[kept] {
			t.Errorf("a new file lacks the %s table", kept)
		}
	}
}

// A file at schema 8 keeps its index sets and collections and loses the four
// tables; the index folder it built is searched as it was.
func TestAFileAtSchema8LosesItsPageTablesAndKeepsItsSets(t *testing.T) {
	t.Setenv("CMARKFIND_INDEX", "")
	db, path := open(t)
	fill(t, db, site(t, threePages))
	if _, err := db.FillCollection(t.Context(), "notes", t.TempDir(), tocLimits()); err != nil {
		t.Fatal(err)
	}
	db.Close()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE pages (address TEXT PRIMARY KEY, site TEXT NOT NULL DEFAULT '', body TEXT NOT NULL DEFAULT '')`,
		`INSERT INTO pages(address, site, body) VALUES ('https://x.example/a.md', 'x', 'old')`,
		`CREATE TABLE excluded (prefix TEXT PRIMARY KEY, added_at TEXT NOT NULL)`,
		`CREATE TABLE attempts (address TEXT PRIMARY KEY, site TEXT NOT NULL, checked_at TEXT NOT NULL)`,
		`CREATE TABLE sites (site TEXT PRIMARY KEY, listed INTEGER NOT NULL DEFAULT 0, updated_at TEXT NOT NULL DEFAULT '')`,
		`UPDATE meta SET value = '8' WHERE key = 'schema_version'`,
	} {
		if _, err := raw.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	raw.Close()

	db2, err := Open(path)
	if err != nil {
		t.Fatalf("open schema 8: %v", err)
	}
	defer db2.Close()
	tb := tables(t, path)
	for _, gone := range []string{"pages", "excluded", "attempts", "sites"} {
		if tb[gone] {
			t.Errorf("the %s table is still there", gone)
		}
	}
	var v string
	db2.sql.QueryRow(`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&v)
	if v != strconv.Itoa(SchemaVersion) {
		t.Errorf("schema_version = %q", v)
	}
	if r := search(t, db2, "badgers"); len(r.Hits) != 1 {
		t.Errorf("hits %v", addresses(r))
	}
	if sets, err := db2.Sets(t.Context()); err != nil || len(sets) < 1 {
		t.Errorf("sets %+v %v", sets, err)
	}
}
