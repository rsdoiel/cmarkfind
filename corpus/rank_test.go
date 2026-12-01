package corpus

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strconv"
	"testing"
)

// Tests for pin and tag, written before the code: they fail
// to compile until Pin, Unpin, Pins, Tag, Untag, Tags, TagsOf, SearchWith,
// SearchOptions, Hit.Pinned, Hit.Tags, Results.Filtered and Stats.Pinned exist.

const (
	strongAddr = "https://example.org/strong.md"
	weakAddr   = "https://example.org/weak.md"
	otherAddr  = "https://example.org/other.md"
)

// rankSite has two pages that match "otter" (strong far better than weak) and
// one that does not.
func rankSite(t *testing.T) string {
	return site(t, map[string]*string{
		"strong.md": s("# Otter otter\n\nOtter otter otter otter.\n"),
		"weak.md":   s("# Rivers\n\nOnce an otter swam by in a long story about rivers, fields, hills and other matters.\n"),
		"other.md":  s("# Badgers\n\nBadgers dig setts.\n"),
	})
}

func rankDB(t *testing.T) *DB {
	t.Helper()
	db, _ := open(t)
	fill(t, db, rankSite(t))
	return db
}

func searchWith(t *testing.T, db *DB, q string, o SearchOptions) *Results {
	t.Helper()
	r, err := db.SearchWith(context.Background(), q, o)
	if err != nil {
		t.Fatalf("searchwith %q: %v", q, err)
	}
	return r
}

func rankSiteBody(name string) *string {
	switch name {
	case "strong.md":
		return s("# Otter otter\n\nOtter otter otter otter.\n")
	case "weak.md":
		return s("# Rivers\n\nOnce an otter swam by in a long story about rivers, fields, hills and other matters.\n")
	}
	return s("# Badgers\n\nBadgers dig setts.\n")
}

func TestSearchWithNoQueryAndNoFilterFindsNothing(t *testing.T) {
	db := rankDB(t)
	if r := searchWith(t, db, "", SearchOptions{}); len(r.Hits) != 0 {
		t.Errorf("hits %v", addresses(r))
	}
}

func TestSearchStaysAndMatchesSearchWith(t *testing.T) {
	db := rankDB(t)
	a := addresses(search(t, db, "otter"))
	b := addresses(searchWith(t, db, "otter", SearchOptions{Limit: 20}))
	if !reflect.DeepEqual(a, b) {
		t.Errorf("%v vs %v", a, b)
	}
}

func TestAVersion3FileUpgradesInPlaceAndKeepsEverything(t *testing.T) {
	db, path := open(t)
	ctx := context.Background()
	fill(t, db, rankSite(t))
	db.Exclude(ctx, "https://example.org/zzz/")
	db.Close()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`DROP TABLE IF EXISTS pins`, `DROP TABLE IF EXISTS tags`, `UPDATE meta SET value = '3' WHERE key = 'schema_version'`} {
		if _, err := raw.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	raw.Close()
	db2, err := Open(path)
	if err != nil {
		t.Fatalf("open v3: %v", err)
	}
	defer db2.Close()
	if len(search(t, db2, "otter").Hits) != 2 {
		t.Error("pages lost")
	}
	if ex, _ := db2.Excluded(ctx); len(ex) != 1 {
		t.Errorf("exclusions %v", ex)
	}
	var v string
	db2.sql.QueryRow(`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&v)
	if v != "8" || SchemaVersion != 8 {
		t.Errorf("schema_version %q, constant %d", v, SchemaVersion)
	}
}

// A program at version 3 refused a newer file by comparing with its own
// constant; this checks the same rule against the current constant (a file one
// version ahead), since the old constant no longer exists to build against.
func TestAFileOneVersionAheadIsRefused(t *testing.T) {
	db, path := open(t)
	db.Close()
	raw, _ := sql.Open("sqlite", path)
	raw.Exec(`UPDATE meta SET value = ? WHERE key = 'schema_version'`, strconv.Itoa(SchemaVersion+1))
	raw.Close()
	if _, err := Open(path); !errors.Is(err, ErrSchema) {
		t.Errorf("err %v", err)
	}
}
