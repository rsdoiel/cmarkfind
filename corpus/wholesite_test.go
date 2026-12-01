package corpus

import (
	"fmt"
	"testing"

	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/toc"
)

// DR-0022: a build of a web site reads the whole set every time. There is no
// conditional request, no batch and no state about what was asked.
func TestARefillAsksForEveryPageAndSendsNoValidators(t *testing.T) {
	db, path := open(t)
	w := newWebSite(t, remote(t))
	fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
	before := fetchedAts(t, path)
	w.mu.Lock()
	w.hits = map[string]int{}
	w.mu.Unlock()
	r, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
	if err != nil || r.Unchanged != 3 || r.Added+r.Updated+r.Gone+r.Failed != 0 {
		t.Fatalf("report %+v err %v", r, err)
	}
	for _, p := range []string{"/a.md", "/b.md", "/c.md"} {
		if w.hit(p) != 1 {
			t.Errorf("%s was asked for %d times, want 1", p, w.hit(p))
		}
		if w.inm(p) != "" {
			t.Errorf("%s was asked for with If-None-Match %q", p, w.inm(p))
		}
	}
	if after := fetchedAts(t, path); fmt.Sprint(before) != fmt.Sprint(after) {
		t.Errorf("an identical page was written again:\n%v\n%v", before, after)
	}
}

func TestANewFileHasNoBatchState(t *testing.T) {
	_, path := open(t)
	tb := tables(t, path)
	for _, gone := range []string{"attempts", "sites"} {
		if tb[gone] {
			t.Errorf("a new file has a %s table", gone)
		}
	}
}

func TestResultsAndStatsCountNothingPending(t *testing.T) {
	db, _ := open(t)
	w := newWebSite(t, remote(t))
	fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
	if _, err := db.Stats(t.Context()); err != nil {
		t.Fatal(err)
	}
	if search(t, db, "badgers").Searched != 3 {
		t.Error("searched count lost")
	}
}
