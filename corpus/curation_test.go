package corpus

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"testing"

)

// two local sites in one corpus, so forgetting one can be seen to leave the other.
func twoSites(t *testing.T, db *DB) (a, b string) {
	t.Helper()
	a = site(t, map[string]*string{"a.md": threePages["a.md"], "b.md": threePages["b.md"]})
	other := "---\ntitle: Dingoes\n---\nDingoes howl at night.\n"
	b = t.TempDir()
	if err := writeSiteAt(b, "https://other.example/", map[string]string{"d.md": other}); err != nil {
		t.Fatal(err)
	}
	fill(t, db, a)
	fill(t, db, b)
	return a, b
}

func TestForgetOneSiteLeavesTheOtherSearchable(t *testing.T) {
	db, _ := open(t)
	a, _ := twoSites(t, db)
	n, err := db.Forget(context.Background(), absOf(t, a))
	if err != nil || n != 2 {
		t.Fatalf("forgot %d, %v", n, err)
	}
	if len(search(t, db, "otter").Hits) != 0 || len(search(t, db, "badgers").Hits) != 0 {
		t.Error("forgotten pages are still found")
	}
	if len(search(t, db, "dingoes").Hits) != 1 {
		t.Error("the other site was touched")
	}
	if r := search(t, db, "dingoes"); r.Searched != 1 {
		t.Errorf("searched %d", r.Searched)
	}
	if n, _ := db.Forget(context.Background(), absOf(t, a)); n != 0 {
		t.Errorf("a second forget removed %d", n)
	}
}

func TestForgetAllEmptiesTheCorpus(t *testing.T) {
	db, _ := open(t)
	twoSites(t, db)
	n, err := db.ForgetAll(context.Background())
	if err != nil || n != 3 {
		t.Fatalf("forgot %d, %v", n, err)
	}
	if search(t, db, "the").Searched != 0 {
		t.Error("pages remain")
	}
}

func TestCountSiteDeletesNothing(t *testing.T) {
	db, _ := open(t)
	a, _ := twoSites(t, db)
	if n, err := db.CountSite(context.Background(), absOf(t, a)); err != nil || n != 2 {
		t.Errorf("count %d, %v", n, err)
	}
	if search(t, db, "otter").Searched != 3 {
		t.Error("CountSite deleted")
	}
}

func TestAVersion1FileIsUpgradedAndKeepsItsPages(t *testing.T) {
	db, path := open(t)
	fill(t, db, site(t, threePages))
	db.Close()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`UPDATE meta SET value = '1' WHERE key = 'schema_version'`} {
		if _, err := raw.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	raw.Close()
	db2, err := Open(path)
	if err != nil {
		t.Fatalf("open v1: %v", err)
	}
	defer db2.Close()
	if len(search(t, db2, "badgers").Hits) != 1 {
		t.Error("pages lost in the upgrade")
	}
	var v string
	db2.sql.QueryRow(`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&v)
	// the upgrade runs to the current version (3 since cmarkfind DR-0004); this pinned "2"
	if v != strconv.Itoa(SchemaVersion) {
		t.Errorf("schema_version %q", v)
	}
}

var _ = strings.Contains
