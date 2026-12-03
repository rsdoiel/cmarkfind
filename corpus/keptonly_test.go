package corpus

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// a search that asks for what is kept only fetches nothing, and says which
// referenced index sets it left out.

// local reports the hits of stored sets, those not of the referenced one.
func local(r *Results) (n int) {
	for _, h := range r.Hits {
		if h.Site != extraName {
			n++
		}
	}
	return n
}

func TestAKeptOnlySearchFetchesNothingAndNamesTheSetItLeftOut(t *testing.T) {
	ctx := context.Background()
	p := newPublisher(t)
	db := withReference(t, p, quick())
	only, err := db.SearchWith(ctx, "river", SearchOptions{Set: extraName, KeptOnly: true})
	if err != nil || len(only.Hits) != 0 || !slices.Equal(only.LeftOut, []string{extraName}) || only.Searched != 0 {
		t.Fatalf("%+v %v", only, err)
	}
	all, err := db.SearchWith(ctx, "river OR otter", SearchOptions{KeptOnly: true})
	if err != nil || !slices.Equal(all.LeftOut, []string{extraName}) || local(all) == 0 || local(all) != len(all.Hits) {
		t.Fatalf("%+v %v", all, err)
	}
	if got := p.take(); len(got) != 0 {
		t.Errorf("asked %q", got)
	}
	if w := db.IndexWarnings(); len(w) != 0 {
		t.Errorf("the response says it, not a warning: %q", w)
	}

	fetched, err := db.SearchWith(ctx, "river OR otter", SearchOptions{Set: extraName})
	if err != nil || len(fetched.Hits) == 0 {
		t.Fatalf("%+v %v", fetched, err)
	}
	p.take()
	again, err := db.SearchWith(ctx, "river OR otter", SearchOptions{KeptOnly: true})
	if err != nil || len(again.LeftOut) != 0 || len(again.Hits) == local(again) || again.Searched <= all.Searched {
		t.Fatalf("%+v %v", again, err)
	}
	if got := p.take(); len(got) != 0 {
		t.Errorf("asked %q", got)
	}
}

func TestASetLackingOnePageTextIsLeftOutWhole(t *testing.T) {
	ctx := context.Background()
	p := newPublisher(t)
	db := withReference(t, p, quick())
	if _, err := db.SearchWith(ctx, "river", SearchOptions{Set: extraName}); err != nil {
		t.Fatal(err)
	}
	pages, err := filepath.Glob(filepath.Join(db.SetIndexDir(extraName), "f", "*"))
	if err != nil || len(pages) < 2 {
		t.Fatal(pages, err)
	}
	os.Remove(pages[0])
	p.take()
	r, err := db.SearchWith(ctx, "river", SearchOptions{KeptOnly: true})
	if err != nil || !slices.Equal(r.LeftOut, []string{extraName}) || local(r) != len(r.Hits) || r.Total != len(r.Hits) {
		t.Fatalf("%+v %v", r, err)
	}
	for _, f := range r.Facets {
		for _, v := range f.Values {
			if strings.Contains(v.Query, "pub.example") {
				t.Errorf("a facet of a set left out: %+v", v)
			}
		}
	}
	if got := p.take(); len(got) != 0 {
		t.Errorf("asked %q", got)
	}
}
