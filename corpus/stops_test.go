package corpus

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/toc"
)

// a build stops at a 429 or 503, and after 3
// other failures in a row; a stopped build leaves the held index set.

// numbered is a site of pages /p0.md and on, each with the body given for it.
func numbered(t *testing.T, bodies ...string) *webSite {
	pages := map[string]string{}
	for i, b := range bodies {
		pages[fmt.Sprintf("/p%d.md", i)] = b
	}
	return newWebSite(t, pages)
}

const good = "# Otters\n\nThe otter swims.\n"

func TestABuildStopsAtA429AndKeepsTheHeldSet(t *testing.T) {
	db, _ := open(t)
	w := numbered(t, good, good, good)
	if _, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{}); err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{429, 503} {
		w.set("/p1.md", fmt.Sprintf("status:%d", status))
		w.set("/p0.md", "# Changed\n\nzebra\n")
		last := w.hit("/p2.md")
		r, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
		var stop *fetch.StopError
		if !errors.As(err, &stop) || stop.Status != status {
			t.Fatalf("%d: %v", status, err)
		}
		if w.hit("/p2.md") != last || r == nil || r.Complete {
			t.Errorf("%d: report %+v, pages asked after it %d", status, r, w.hit("/p2.md")-last)
		}
		if n := len(search(t, db, "zebra").Hits); n != 0 {
			t.Errorf("%d: the held set changed", status)
		}
		if n := len(search(t, db, "otter").Hits); n != 3 {
			t.Errorf("%d: %d hits in the held set", status, n)
		}
	}
}

func TestABuildStopsAfterThreeFailuresInARow(t *testing.T) {
	for name, c := range map[string]struct {
		bodies []string
		asked  int // pages asked
		stops  bool
	}{
		"three":                 {[]string{"status:500", "status:403", "status:502", good}, 3, true},
		"a success restarts":    {[]string{"status:500", "status:500", good, "status:500", "status:500"}, 5, false},
		"a 404 restarts":        {[]string{"status:500", "status:500", "status:404", "status:500", "status:500"}, 5, false},
		"a 410 restarts":        {[]string{"status:403", "status:403", "status:410", "status:403"}, 4, false},
		"three after a success": {[]string{good, "status:401", "status:500", "status:500", good}, 4, true},
	} {
		db, _ := open(t)
		w := numbered(t, c.bodies...)
		_, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
		asked := 0
		for i := range c.bodies {
			asked += w.hit(fmt.Sprintf("/p%d.md", i))
		}
		if asked != c.asked || errors.Is(err, fetch.ErrStopped) != c.stops || !errors.Is(err, fetch.ErrUnavailable) {
			t.Errorf("%s: asked %d, err %v", name, asked, err)
		}
		if c.stops && !strings.Contains(err.Error(), "3 failures in a row") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
