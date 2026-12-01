package corpus

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// Phase 8 (cmarkfind DR-0018): what the server needs of the corpus: a total
// that does not depend on the page, an offset, a search that never builds, and
// a place for the server's settings.

func manyPages(n int, word string) map[string]string {
	m := map[string]string{}
	for i := 0; i < n; i++ {
		m[fmt.Sprintf("p%03d.md", i)] = fmt.Sprintf("# Page %d\n\n%s on page %d\n", i, word, i)
	}
	return m
}

func addrsOf(r *Results) []string {
	var out []string
	for _, h := range r.Hits {
		out = append(out, h.Address)
	}
	return out
}

func TestMetaStoresReadsAndDeletesAKeyAndKeepsTheSchemaVersion(t *testing.T) {
	db, path := open(t)
	ctx := context.Background()
	if v, ok, err := db.Meta(ctx, "server_port"); err != nil || ok || v != "" {
		t.Fatalf("an unset key: %q %v %v", v, ok, err)
	}
	if err := db.SetMeta(ctx, "server_port", "8123"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMeta(ctx, "server_port", "9000"); err != nil { // replaces
		t.Fatal(err)
	}
	if v, ok, err := db.Meta(ctx, "server_port"); err != nil || !ok || v != "9000" {
		t.Fatalf("after a replace: %q %v %v", v, ok, err)
	}
	db.Close()
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if v, ok, _ := again.Meta(ctx, "server_port"); !ok || v != "9000" {
		t.Errorf("not kept across a reopen: %q %v", v, ok)
	}
	if err := again.DeleteMeta(ctx, "server_port"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := again.Meta(ctx, "server_port"); ok {
		t.Error("a deleted key is still there")
	}
	if err := again.DeleteMeta(ctx, "never_set"); err != nil {
		t.Errorf("deleting a key that is not there: %v", err)
	}
	if v, ok, _ := again.Meta(ctx, "schema_version"); !ok || v == "" {
		t.Errorf("the schema version was lost: %q %v", v, ok)
	}
}

func TestTotalIsEveryMatchWhateverThePageAndOffsetCutsPagesWithoutGapsOrRepeats(t *testing.T) {
	db, _ := open(t)
	fill(t, db, hostFolder(t, "a.example", manyPages(250, "tomatoes")))
	ctx := context.Background()
	all, err := db.SearchWith(ctx, "tomatoes", SearchOptions{Limit: 250})
	if err != nil || len(all.Hits) != 250 || all.Total != 250 {
		t.Fatalf("all: %d hits, total %d, %v", len(all.Hits), all.Total, err)
	}
	var walked []string
	for off := 0; off < 300; off += 100 {
		r, err := db.SearchWith(ctx, "tomatoes", SearchOptions{Limit: 100, Offset: off})
		if err != nil {
			t.Fatal(err)
		}
		if r.Total != 250 {
			t.Errorf("offset %d: total %d, want 250", off, r.Total)
		}
		walked = append(walked, addrsOf(r)...)
		if want := []int{100, 100, 50}[off/100]; len(r.Hits) != want {
			t.Errorf("offset %d: %d hits, want %d", off, len(r.Hits), want)
		}
	}
	if strings.Join(walked, " ") != strings.Join(addrsOf(all), " ") {
		t.Error("three pages are not the one list, in order, with no gap or repeat")
	}
	past, err := db.SearchWith(ctx, "tomatoes", SearchOptions{Limit: 100, Offset: 400})
	if err != nil || len(past.Hits) != 0 || past.Total != 250 {
		t.Errorf("past the end: %d hits, total %d, %v", len(past.Hits), past.Total, err)
	}
	small, _ := db.SearchWith(ctx, "tomatoes", SearchOptions{Limit: 3})
	if small.Total != 250 || len(small.Hits) != 3 {
		t.Errorf("a small page: %d hits, total %d", len(small.Hits), small.Total)
	}
	none, _ := db.SearchWith(ctx, "zebra", SearchOptions{Limit: 10})
	if none.Total != 0 || len(none.Hits) != 0 {
		t.Errorf("no match: %d hits, total %d", len(none.Hits), none.Total)
	}
}

func TestTotalCountsTheSetsSearchedAfterCurationAndNoneMore(t *testing.T) {
	db, _ := open(t)
	ctx := context.Background()
	fill(t, db, hostFolder(t, "a.example", manyPages(30, "tomatoes")))
	fill(t, db, hostFolder(t, "b.example", manyPages(20, "tomatoes")))
	if r, _ := db.SearchWith(ctx, "tomatoes", SearchOptions{Limit: 5}); r.Total != 50 {
		t.Errorf("two sets: total %d, want 50", r.Total)
	}
	sets, _ := db.Sets(ctx)
	var one string
	for _, s := range sets {
		if s.Pages == 20 {
			one = s.Name
		}
	}
	if r, _ := db.SearchWith(ctx, "tomatoes", SearchOptions{Limit: 5, Set: one}); r.Total != 20 {
		t.Errorf("one set: total %d, want 20", r.Total)
	}
}
