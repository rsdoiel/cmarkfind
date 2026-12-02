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

const emptyOutline = `<?xml version="1.0"?><opml version="2.0"><head/><body/></opml>`

// included is a site whose outline lists an include for each answer, then the pages.
func included(t *testing.T, includes, pages []string) (*webSite, []string) {
	w := numbered(t, pages...)
	var list []string
	for i, b := range includes {
		p := fmt.Sprintf("/i%d.opml", i)
		w.set(p, b)
		list = append(list, p)
	}
	for i := range pages {
		list = append(list, fmt.Sprintf("/p%d.md", i))
	}
	return w, list
}

func (w *webSite) asked(format string, n int) (total int) {
	for i := range n {
		total += w.hit(fmt.Sprintf(format, i))
	}
	return total
}

func TestFailingIncludesStopABuildAndKeepTheHeldSet(t *testing.T) {
	for status, want := range map[int]int{429: 1, 503: 1, 500: 3, 403: 3} {
		db, _ := open(t)
		b := fmt.Sprintf("status:%d", status)
		w, list := included(t, []string{b, b, b, b, b}, []string{good})
		w.list("/p0.md")
		if _, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{}); err != nil {
			t.Fatal(err)
		}
		w.set("/p0.md", "# Changed\n\nzebra\n")
		w.list(list...)
		before := w.hit("/p0.md")
		_, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
		if !errors.Is(err, fetch.ErrStopped) || !errors.Is(err, fetch.ErrUnavailable) {
			t.Errorf("%d: %v", status, err)
		}
		if n := w.asked("/i%d.opml", 5); n != want || w.hit("/p0.md") != before {
			t.Errorf("%d: includes asked %d, pages asked %d", status, n, w.hit("/p0.md")-before)
		}
		if len(search(t, db, "zebra").Hits) != 0 || len(search(t, db, "otter").Hits) != 1 {
			t.Errorf("%d: the held set changed", status)
		}
	}
}

func TestFailuresInOutlinesAndPagesCountAsOneRun(t *testing.T) {
	db, _ := open(t)
	w, list := included(t, []string{"status:500", "status:500"}, []string{"status:500", good})
	w.list(list...)
	_, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
	if !errors.Is(err, fetch.ErrStopped) || w.hit("/p0.md") != 1 || w.hit("/p1.md") != 0 {
		t.Errorf("err %v, pages asked %d and %d", err, w.hit("/p0.md"), w.hit("/p1.md"))
	}
}

func TestAMissingOrReadIncludeStartsTheCountAgain(t *testing.T) {
	for name, middle := range map[string]string{"404": "status:404", "read": emptyOutline} {
		db, _ := open(t)
		w, list := included(t, []string{"status:500", "status:500", middle, "status:500", "status:500"}, []string{good})
		w.list(list...)
		_, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
		if errors.Is(err, fetch.ErrStopped) || w.hit("/p0.md") != 1 {
			t.Errorf("%s: err %v, page asked %d", name, err, w.hit("/p0.md"))
		}
	}
}

func TestAStartingOutlineThatSaysStopIsAStop(t *testing.T) {
	for _, status := range []int{429, 503} {
		db, _ := open(t)
		w := numbered(t, good)
		w.set("/.well-known/toc.opml", fmt.Sprintf("status:%d", status))
		_, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
		var stop *fetch.StopError
		if !errors.As(err, &stop) || stop.Status != status || errors.Is(err, toc.ErrNoOutline) {
			t.Errorf("%d: %v", status, err)
		}
	}
}

// twoPart is a site with a page in its outline and a page in an include, built once.
func twoPart(t *testing.T) (*DB, *webSite) {
	db, _ := open(t)
	w := numbered(t, good, "# Zebra\n\nzebra\n")
	w.set("/i.opml", fmt.Sprintf(`<?xml version="1.0"?><opml version="2.0"><head/><body><outline text="z" url="%s/p1.md"/></body></opml>`, w.srv.URL))
	w.list("/p0.md", "/i.opml")
	if _, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{}); err != nil {
		t.Fatal(err)
	}
	return db, w
}

func TestAFailedIncludeKeepsTheHeldSet(t *testing.T) {
	for name, c := range map[string]struct {
		body string
		want error
	}{
		"500":            {"status:500", fetch.ErrUnavailable},
		"403":            {"status:403", fetch.ErrUnavailable},
		"not an outline": {"<html>sorry</html>", fetch.ErrData},
	} {
		db, w := twoPart(t)
		w.set("/i.opml", c.body)
		w.set("/p0.md", "# Changed\n\nbadger\n")
		r, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
		if !errors.Is(err, c.want) || !strings.Contains(err.Error(), "/i.opml") {
			t.Errorf("%s: %v", name, err)
		}
		if r == nil || r.Failed != 1 || r.Gone != 0 {
			t.Errorf("%s: report %+v", name, r)
		}
		if len(search(t, db, "zebra").Hits) != 1 || len(search(t, db, "badger").Hits) != 0 {
			t.Errorf("%s: the held set changed", name)
		}
	}
}

func TestAnIncludeThatIsNotThereTakesItsPagesAway(t *testing.T) {
	for _, status := range []int{404, 410} {
		db, w := twoPart(t)
		w.set("/i.opml", fmt.Sprintf("status:%d", status))
		r, err := fillRemote(t, db, w, fetch.Options{}, toc.Limits{})
		if err != nil || r.Failed != 0 || r.Gone != 1 {
			t.Errorf("%d: %+v %v", status, r, err)
		}
		if len(search(t, db, "zebra").Hits) != 0 {
			t.Errorf("%d: the page is still found", status)
		}
	}
}
