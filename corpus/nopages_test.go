package corpus

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/toc"
)

func pageRows(t *testing.T, db *DB) int {
	t.Helper()
	var n int
	if err := db.sql.QueryRow(`SELECT count(*) FROM pages`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// DR-0022: a fill keeps nothing of a page; the index set is all that is left.
func TestAFillStoresNoPagesAndTheSetIsSearchableAndCounted(t *testing.T) {
	ctx := context.Background()
	t.Setenv("CMARKFIND_INDEX", "")
	db, _ := open(t)
	fill(t, db, site(t, threePages))
	if n := pageRows(t, db); n != 0 {
		t.Errorf("a local fill stored %d pages", n)
	}
	w := newWebSite(t, remote(t))
	if _, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{}); err != nil {
		t.Fatal(err)
	}
	if n := pageRows(t, db); n != 0 {
		t.Errorf("a web fill stored %d pages", n)
	}
	dir := t.TempDir()
	os.WriteFile(dir+"/n.md", []byte("# Note\n\nQuokkas.\n"), 0o644)
	if _, err := db.FillCollection(ctx, "notes", dir, toc.Limits{}); err != nil {
		t.Fatal(err)
	}
	if n := pageRows(t, db); n != 0 {
		t.Errorf("a collection fill stored %d pages", n)
	}
	sets, err := db.Sets(ctx)
	if err != nil || len(sets) != 3 {
		t.Fatalf("sets %+v %v", sets, err)
	}
	for _, s := range sets {
		if s.Pages == 0 || !s.Built {
			t.Errorf("set %s: %d pages, built %v", s.Name, s.Pages, s.Built)
		}
	}
	if r := search(t, db, "quokkas"); len(r.Hits) != 1 || r.Hits[0].Title != "Note" || r.Hits[0].Tier != "own" {
		t.Errorf("collection hit %+v", r.Hits)
	}
	if r := search(t, db, "badgers"); len(r.Hits) == 0 || r.Searched != 7 {
		t.Errorf("hits %d searched %d", len(r.Hits), r.Searched)
	}
	st, err := db.Stats(ctx)
	if err != nil || st.Pages != 7 {
		t.Errorf("stats %+v %v", st, err)
	}
}

// A run with a failed page leaves the index set as it was (DR-0022 item 2).
func TestAFailedPageLeavesThePreviousIndexSetAsItWas(t *testing.T) {
	t.Setenv("CMARKFIND_INDEX", "")
	db, _ := open(t)
	w := newWebSite(t, remote(t))
	fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
	w.set("/b.md", "status:500")
	w.set("/c.md", "# Crane\n\nNow about herons.\n")
	r, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
	if err == nil || r.Failed != 1 {
		t.Fatalf("report %+v err %v", r, err)
	}
	if len(search(t, db, "badgers").Hits) != 1 {
		t.Error("the previous page is gone from the index")
	}
	if len(search(t, db, "herons").Hits) != 0 {
		t.Error("a half-finished run replaced part of the index")
	}
}

// Search never builds: a set whose index is gone is reported, not rebuilt.
func TestASearchNeverRebuildsAMissingIndex(t *testing.T) {
	ctx := context.Background()
	t.Setenv("CMARKFIND_INDEX", "")
	db, _ := open(t)
	fill(t, db, site(t, threePages))
	sets, _ := db.Sets(ctx)
	if len(sets) != 1 {
		t.Fatalf("sets %+v", sets)
	}
	if err := os.RemoveAll(sets[0].IndexDir); err != nil {
		t.Fatal(err)
	}
	r, err := db.SearchWith(ctx, "badgers", SearchOptions{Limit: 20})
	if err == nil && len(r.Hits) != 0 {
		t.Errorf("hits from an index that is not there: %+v", r.Hits)
	}
	_, err = db.SearchWith(ctx, "badgers", SearchOptions{Limit: 20, Set: sets[0].Name})
	if !errors.Is(err, ErrNeedsBuild) {
		t.Errorf("search-set of a missing index: %v, want ErrNeedsBuild", err)
	}
	if _, err := os.Stat(sets[0].IndexDir + "/manifest.json"); err == nil {
		t.Error("a search wrote an index")
	}
}
