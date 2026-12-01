package corpus

import (
	"database/sql"
	"strconv"
	"testing"
)

// PL-0002: schema 8 has no pins or tags tables (DR-0021 items 9 and 10). A file
// at schema 7 that has them is upgraded in place by dropping those two tables
// and nothing else.
func TestSchema8DropsThePinsAndTagsTablesAndKeepsEverythingElse(t *testing.T) {
	t.Setenv("CMARKFIND_INDEX", "")
	db, path := open(t)
	fill(t, db, site(t, threePages))
	db.Close()

	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`CREATE TABLE pins (address TEXT PRIMARY KEY, added_at TEXT NOT NULL);
CREATE TABLE tags (address TEXT NOT NULL, tag TEXT NOT NULL, added_at TEXT NOT NULL, PRIMARY KEY (address, tag));
INSERT INTO pins VALUES ('https://example.org/a.md', 'x'); INSERT INTO tags VALUES ('https://example.org/a.md', 'x', 'x');
UPDATE meta SET value = '7' WHERE key = 'schema_version'`); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	db2, err := Open(path)
	if err != nil {
		t.Fatalf("open schema 7: %v", err)
	}
	defer db2.Close()
	if SchemaVersion < 8 {
		t.Errorf("SchemaVersion = %d, want at least 8", SchemaVersion)
	}
	var v string
	db2.sql.QueryRow(`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&v)
	if v != strconv.Itoa(SchemaVersion) {
		t.Errorf("schema_version = %q, want %d", v, SchemaVersion)
	}
	tb := tables(t, path)
	for _, gone := range []string{"pins", "tags"} {
		if tb[gone] {
			t.Errorf("the %s table is still there", gone)
		}
	}
	for _, kept := range []string{"sets", "collections"} {
		if !tb[kept] {
			t.Errorf("the %s table was lost", kept)
		}
	}
}

func TestANewFileHasNoPinsOrTagsTable(t *testing.T) {
	db, path := open(t)
	db.Close()
	tb := tables(t, path)
	if tb["pins"] || tb["tags"] {
		t.Errorf("a new file has pins or tags: %v", tb)
	}
}
