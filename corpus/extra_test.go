package corpus

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rsdoiel/cmarkfind/index"
)

// cmarkfind DR-0020: a search can include index sets that are not stored, an
// index a caller opened (a site's published index), searched with the stored
// sets in one ranking and never written.

const extraName = "https://pub.example/.well-known/toc.opml"

var extraBuilt = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func extraDocs() []index.Doc {
	return []index.Doc{
		{Address: "https://pub.example/river.md", Title: "River notes", Description: "Water", Body: "# River\n\nThe river runs past the otter holt. Rivers flood in spring."},
		{Address: "https://pub.example/otters.md", Title: "Otters", Body: "# Otters\n\nOtters play in the river and in the sea."},
		{Address: "https://pub.example/misc.md", Title: "Misc", Body: "Nothing about animals. Only a quick brown fox."},
	}
}

// builtIndex writes a published-style index and opens it.
func builtIndex(t *testing.T, gen uint64) (string, *index.Index) {
	t.Helper()
	dir := t.TempDir()
	if err := index.Build(dir, extraDocs(), index.BuildOptions{Generation: gen, Built: extraBuilt}); err != nil {
		t.Fatal(err)
	}
	ix, err := index.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, ix
}

func serveDir(t *testing.T, dir string) string {
	t.Helper()
	srv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	t.Cleanup(srv.Close)
	return srv.URL + "/manifest.json"
}

func hitsOf(r *Results) []string {
	var out []string
	for _, h := range r.Hits {
		out = append(out, fmt.Sprintf("%s|%s|%s|%s", h.Address, h.Title, h.Site, h.Tier))
	}
	return out
}

func treeHash(t *testing.T, dir string) string {
	t.Helper()
	var parts []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			parts = append(parts, fmt.Sprintf("%s=%x", p, sha256.Sum256(b)))
		}
		return nil
	})
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

func filledDB(t *testing.T) *DB { return filledDBAt(t, site(t, threePages)) }

// filledDBAt fills a new corpus from root, so two corpora filled from one root
// have the same set name.
func filledDBAt(t *testing.T, root string) *DB {
	t.Helper()
	t.Setenv("CMARKFIND_INDEX", "")
	db, _ := open(t)
	fill(t, db, root)
	return db
}

func TestAnExtraSetIsRankedWithTheStoredSetsAsIfItWereStored(t *testing.T) {
	ctx := context.Background()
	dir, ix := builtIndex(t, 1)
	manifest := serveDir(t, dir)
	root := site(t, threePages)
	for _, q := range []string{"river", "otter", "otters river", "swims", "fox"} {
		withExtra := filledDBAt(t, root)
		got, err := withExtra.SearchWith(ctx, q, SearchOptions{Limit: 20, Extra: []ExtraSet{{Name: extraName, Index: ix}}})
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		stored := filledDBAt(t, root)
		if _, err := stored.AddRemoteSet(ctx, extraName, "reference", manifest); err != nil {
			t.Fatal(err)
		}
		want, err := stored.SearchWith(ctx, q, SearchOptions{Limit: 20})
		if err != nil {
			t.Fatal(err)
		}
		if g, w := strings.Join(hitsOf(got), "\n"), strings.Join(hitsOf(want), "\n"); g != w {
			t.Errorf("%q: with an extra set\n%s\nstored the same set\n%s", q, g, w)
		}
		if got.Total != want.Total || got.Searched != want.Searched {
			t.Errorf("%q: total %d searched %d; stored: total %d searched %d", q, got.Total, got.Searched, want.Total, want.Searched)
		}
	}
	// the extra set's hits are really there, with the reference tier
	db := filledDBAt(t, root)
	r, _ := db.SearchWith(ctx, "river", SearchOptions{Limit: 20, Extra: []ExtraSet{{Name: extraName, Index: ix}}})
	seen := false
	for _, h := range r.Hits {
		if strings.HasPrefix(h.Address, "https://pub.example/") && h.Tier == "reference" && h.Site == extraName {
			seen = true
		}
	}
	if !seen {
		t.Errorf("no hit of the extra set: %v", hitsOf(r))
	}
}

func TestSearchingAnExtraSetWritesNothing(t *testing.T) {
	ctx := context.Background()
	_, ix := builtIndex(t, 1)
	db, path := open(t)
	t.Setenv("CMARKFIND_INDEX", "")
	fill(t, db, site(t, threePages))
	beforeIdx := treeHash(t, db.IndexDir())
	_ = path
	if _, err := db.SearchWith(ctx, "river", SearchOptions{Limit: 20, Extra: []ExtraSet{{Name: extraName, Index: ix}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SearchWith(ctx, "otter", SearchOptions{Limit: 20, Extra: []ExtraSet{{Name: extraName, Index: ix}}, NoBuild: true}); err != nil {
		t.Fatal(err)
	}
	if after := treeHash(t, db.IndexDir()); after != beforeIdx {
		t.Error("the index folder changed")
	}
	sets, err := db.Sets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sets {
		if s.Name == extraName {
			t.Error("the extra set became a stored set")
		}
	}
}

func TestAnExtraSetWithAStoredSetsNameIsIgnoredAndNotCountedTwice(t *testing.T) {
	ctx := context.Background()
	dir, _ := builtIndex(t, 1)
	manifest := serveDir(t, dir)
	db := filledDB(t)
	if _, err := db.AddRemoteSet(ctx, extraName, "mirror", manifest); err != nil {
		t.Fatal(err)
	}
	base, _ := db.SearchWith(ctx, "river", SearchOptions{Limit: 20})
	// an extra under that name holds different pages; the stored set wins
	other := t.TempDir()
	if err := index.Build(other, []index.Doc{{Address: "https://pub.example/impostor.md", Title: "Impostor", Body: "river river river"}}, index.BuildOptions{Generation: 9, Built: extraBuilt}); err != nil {
		t.Fatal(err)
	}
	ix, err := index.Open(other)
	if err != nil {
		t.Fatal(err)
	}
	got, err := db.SearchWith(ctx, "river", SearchOptions{Limit: 20, Extra: []ExtraSet{{Name: extraName, Index: ix}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(hitsOf(got), "\n") != strings.Join(hitsOf(base), "\n") || got.Searched != base.Searched {
		t.Errorf("a stored set's name was taken over by an extra:\n%v\nwant\n%v", hitsOf(got), hitsOf(base))
	}
	for _, h := range got.Hits {
		if strings.Contains(h.Address, "impostor") {
			t.Error("the impostor's page is in the results")
		}
	}
}

func TestAnExtraNameGivenTwiceIsSearchedOnce(t *testing.T) {
	_, ix := builtIndex(t, 1)
	db := filledDB(t)
	once, _ := db.SearchWith(context.Background(), "river", SearchOptions{Limit: 20, Extra: []ExtraSet{{Name: extraName, Index: ix}}})
	twice, err := db.SearchWith(context.Background(), "river", SearchOptions{Limit: 20, Extra: []ExtraSet{{Name: extraName, Index: ix}, {Name: extraName, Index: ix}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(hitsOf(once), "\n") != strings.Join(hitsOf(twice), "\n") || once.Searched != twice.Searched {
		t.Errorf("a name twice changed the results:\n%v\n%v", hitsOf(once), hitsOf(twice))
	}
}

func TestSearchedCountsTheExtraSetsPages(t *testing.T) {
	_, ix := builtIndex(t, 1)
	db := filledDB(t)
	base, _ := db.SearchWith(context.Background(), "river", SearchOptions{Limit: 20})
	with, _ := db.SearchWith(context.Background(), "river", SearchOptions{Limit: 20, Extra: []ExtraSet{{Name: extraName, Index: ix}}})
	if with.Searched != base.Searched+ix.Count() {
		t.Errorf("searched %d, want %d + %d", with.Searched, base.Searched, ix.Count())
	}
}

func TestSetNamingAnExtraSearchesItAloneAndAnUnknownNameIsStillAnError(t *testing.T) {
	ctx := context.Background()
	_, ix := builtIndex(t, 1)
	db := filledDB(t)
	r, err := db.SearchWith(ctx, "river", SearchOptions{Limit: 20, Set: extraName, Extra: []ExtraSet{{Name: extraName, Index: ix}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Hits) == 0 {
		t.Fatal("no hits from the extra set alone")
	}
	for _, h := range r.Hits {
		if !strings.HasPrefix(h.Address, "https://pub.example/") {
			t.Errorf("a stored set's page in a search of the extra set alone: %s", h.Address)
		}
	}
	if r.Searched != ix.Count() {
		t.Errorf("searched %d, want only the extra set's %d", r.Searched, ix.Count())
	}
	if _, err := db.SearchWith(ctx, "river", SearchOptions{Limit: 20, Set: "https://nowhere.example/.well-known/toc.opml", Extra: []ExtraSet{{Name: extraName, Index: ix}}}); !errors.Is(err, ErrNoSet) {
		t.Errorf("an unknown set name: %v", err)
	}
}

// corrupt makes every shard of the index a few bytes of nothing.
func corrupt(t *testing.T, dir string) {
	t.Helper()
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() != "manifest.json" {
			os.WriteFile(p, []byte("xx"), 0o644)
		}
		return nil
	})
}

func TestAnExtraSetThatCannotBeReadIsLeftOutWithAWarningAndTheRestIsSearched(t *testing.T) {
	ctx := context.Background()
	dir, ix := builtIndex(t, 1)
	corrupt(t, dir)
	db := filledDB(t)
	r, err := db.SearchWith(ctx, "river", SearchOptions{Limit: 20, Extra: []ExtraSet{{Name: extraName, Index: ix}}})
	if err != nil {
		t.Fatalf("a bad extra set failed the whole search: %v", err)
	}
	if len(r.Hits) == 0 {
		t.Error("the stored sets were not searched")
	}
	for _, h := range r.Hits {
		if strings.HasPrefix(h.Address, "https://pub.example/") {
			t.Errorf("a hit from the broken extra set: %s", h.Address)
		}
	}
	warned := false
	for _, w := range db.IndexWarnings() {
		if strings.Contains(w, extraName) {
			warned = true
		}
	}
	if !warned {
		t.Errorf("no warning names the extra set: %v", db.IndexWarnings())
	}
	// named alone, the failure is the error
	if _, err := db.SearchWith(ctx, "river", SearchOptions{Limit: 20, Set: extraName, Extra: []ExtraSet{{Name: extraName, Index: ix}}}); err == nil {
		t.Error("the broken extra set, searched alone, gave no error")
	}
	// and a nil index is ignored, not a crash
	if _, err := db.SearchWith(ctx, "river", SearchOptions{Limit: 20, Extra: []ExtraSet{{Name: "https://nil.example/", Index: nil}}}); err != nil {
		t.Errorf("a nil index: %v", err)
	}
}

func TestCurationAppliesToAnExtraSetsHits(t *testing.T) {
	ctx := context.Background()
	_, ix := builtIndex(t, 1)
	db := filledDB(t)
	if _, err := db.Exclude(ctx, "https://pub.example/river"); err != nil {
		t.Fatal(err)
	}
	r, err := db.SearchWith(ctx, "river", SearchOptions{Limit: 20, Extra: []ExtraSet{{Name: extraName, Index: ix}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range r.Hits {
		if strings.Contains(h.Address, "pub.example/river") {
			t.Errorf("an excluded address came back: %s", h.Address)
		}
	}
	if _, err := db.Pin(ctx, "https://pub.example/otters.md"); err != nil {
		t.Fatal(err)
	}
	r, _ = db.SearchWith(ctx, "river", SearchOptions{Limit: 20, Extra: []ExtraSet{{Name: extraName, Index: ix}}})
	if len(r.Hits) == 0 || r.Hits[0].Address != "https://pub.example/otters.md" || !r.Hits[0].Pinned {
		t.Errorf("a pinned address of the extra set should come first: %v", hitsOf(r))
	}
}

func TestSetNamingAStoredSetSearchesOnlyThatSetNotTheExtras(t *testing.T) {
	ctx := context.Background()
	_, ix := builtIndex(t, 1)
	db := filledDB(t)
	sets, err := db.Sets(ctx)
	if err != nil || len(sets) != 1 {
		t.Fatalf("sets %v %v", sets, err)
	}
	r, err := db.SearchWith(ctx, "river", SearchOptions{Limit: 20, Set: sets[0].Name, Extra: []ExtraSet{{Name: extraName, Index: ix}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range r.Hits {
		if strings.HasPrefix(h.Address, "https://pub.example/") {
			t.Errorf("an extra set's page in a search of one stored set: %s", h.Address)
		}
	}
	base, _ := db.SearchWith(ctx, "river", SearchOptions{Limit: 20, Set: sets[0].Name})
	if r.Searched != base.Searched {
		t.Errorf("searched %d, want only the stored set's %d", r.Searched, base.Searched)
	}
}
