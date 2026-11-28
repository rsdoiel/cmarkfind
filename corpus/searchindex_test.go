package corpus

import (
	"context"
	"strings"
	"testing"

	"github.com/rsdoiel/cmarkfind/index"
)

// corpus.SearchIndex searches one opened index with no corpus at all (a site's
// published index, for a reader with no corpus): the same hits as searching
// the index as an extra set of a corpus, and nothing is written or opened.

func TestSearchIndexGivesTheHitsAnExtraSetAloneGives(t *testing.T) {
	ctx := context.Background()
	_, ix := builtIndex(t, 1)
	db := filledDB(t)
	for _, q := range []string{"river", "otter", "otters river", "fox", "nothing-matches-this"} {
		want, err := db.SearchWith(ctx, q, SearchOptions{Limit: 20, Set: extraName, Extra: []ExtraSet{{Name: extraName, Index: ix}}})
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		got, err := SearchIndex(ctx, ix, extraName, q, SearchOptions{Limit: 20})
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		if g, w := strings.Join(hitsOf(got), "\n"), strings.Join(hitsOf(want), "\n"); g != w {
			t.Errorf("%q: SearchIndex\n%s\nthe extra set alone\n%s", q, g, w)
		}
		if got.Total != want.Total || got.Searched != ix.Count() {
			t.Errorf("%q: total %d searched %d; want total %d searched %d", q, got.Total, got.Searched, want.Total, ix.Count())
		}
		for i := range got.Hits {
			if got.Hits[i].Snippet != want.Hits[i].Snippet {
				t.Errorf("%q hit %d: snippet %q, want %q", q, i, got.Hits[i].Snippet, want.Hits[i].Snippet)
			}
		}
	}
}

func TestSearchIndexPagesAndLimits(t *testing.T) {
	_, ix := builtIndex(t, 1)
	all, err := SearchIndex(context.Background(), ix, extraName, "river", SearchOptions{Limit: 20})
	if err != nil || len(all.Hits) < 2 {
		t.Fatalf("%v %d", err, len(all.Hits))
	}
	one, _ := SearchIndex(context.Background(), ix, extraName, "river", SearchOptions{Limit: 1})
	if len(one.Hits) != 1 || one.Total != all.Total || one.Hits[0].Address != all.Hits[0].Address {
		t.Errorf("limit 1: %v total %d (want %d)", hitsOf(one), one.Total, all.Total)
	}
	next, _ := SearchIndex(context.Background(), ix, extraName, "river", SearchOptions{Limit: 1, Offset: 1})
	if len(next.Hits) != 1 || next.Hits[0].Address != all.Hits[1].Address {
		t.Errorf("offset 1: %v", hitsOf(next))
	}
}

func TestSearchIndexEmptyOrBadQueriesAndANilIndexAreNotACrash(t *testing.T) {
	_, ix := builtIndex(t, 1)
	for _, q := range []string{"", "   ", `(unclosed`, `"`} {
		if r, err := SearchIndex(context.Background(), ix, extraName, q, SearchOptions{}); err != nil && r != nil {
			t.Errorf("%q: result and error together", q)
		}
	}
	if _, err := SearchIndex(context.Background(), nil, extraName, "river", SearchOptions{}); err == nil {
		t.Error("a nil index gave no error")
	}
}

func TestSearchIndexOfAnUnreadableIndexIsAnErrorNotAPanic(t *testing.T) {
	dir, ix := builtIndex(t, 1)
	corrupt(t, dir)
	if _, err := SearchIndex(context.Background(), ix, extraName, "river", SearchOptions{}); err == nil {
		t.Error("no error for an index whose files are gone bad")
	}
}

var _ = index.Doc{}
