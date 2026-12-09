package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Through the verbs: pace, refusals, stops and the pause floor.

// failing is a site whose paths answer a status.
func failing(t *testing.T, st map[string]int) *httptest.Server {
	t.Helper()
	next := webSite(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s := st[r.URL.Path]; s != 0 {
			w.WriteHeader(s)
			return
		}
		next.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestBuildPauseUnderOneSecondIsAUsageError(t *testing.T) {
	srv := webSite(t)
	for _, p := range []string{"0s", "999ms"} {
		r := do(t, onFile, dbPath(t), "indexer", "build", "-pause", p, srv.URL)
		if r.code != 2 || !strings.Contains(r.errOut, "-pause") {
			t.Errorf("%s: %+v", p, r)
		}
	}
	resetWaits()
	if r := do(t, onFile, dbPath(t), "indexer", "build", "-pause", "3s", srv.URL); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if w := waited(); len(w) < 4 || slices.Max(w).Round(time.Second) != 3*time.Second {
		t.Errorf("waits %v", w)
	}
}

func TestBuildStoppedExits69(t *testing.T) {
	r := do(t, onFile, dbPath(t), "indexer", "build", failing(t, map[string]int{"/b.md": 429}).URL)
	if r.code != 69 || !strings.Contains(r.errOut, "429") {
		t.Errorf("%+v", r)
	}
	if strings.Contains(r.out, "the index set holds the pages that were read") {
		t.Errorf("a stopped build writes nothing: %q", r.out)
	}
	db := filled(t)
	do(t, onFile, db, "indexer", "robots", "off")
	r = do(t, onFile, db, "indexer", "build", failing(t, map[string]int{"/robots.txt": 500}).URL)
	if r.code != 69 || !strings.Contains(r.errOut, "robots.txt answered HTTP 500") {
		t.Errorf("robots off: %+v", r)
	}
}

func TestDownloadSaysItsPlanPausesAndKeepsTheCrawlDelayWithRobotsOff(t *testing.T) {
	s := publish(t, buildPublished(t, 1))
	db := newDB(t)
	resetWaits()
	r := do(t, onFile, db, "indexer", "download", s.root())
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.errOut, "cmarkfind: downloading ") || !strings.Contains(r.errOut, "one at a time, at least 1s apart") {
		t.Errorf("no plan: %q", r.errOut)
	}
	if got := s.asked(); got[0] != "/robots.txt" || len(waited()) != len(got)-1 {
		t.Errorf("asked %d first %s, waits %d", len(got), got[0], len(waited()))
	}
	slow := publish(t, buildPublished(t, 1))
	slow.put("/robots.txt", "User-agent: *\nCrawl-delay: 3600\n")
	do(t, onFile, db, "indexer", "robots", "off")
	for _, verb := range []string{"download", "reference"} {
		r = do(t, onFile, db, "indexer", verb, slow.root())
		if r.code != 1 || !strings.Contains(r.errOut, "Crawl-delay of 1h0m0s") {
			t.Errorf("%s: %+v", verb, r)
		}
	}
	if got := slow.asked(); !slices.Equal(got, []string{"/robots.txt", "/robots.txt"}) {
		t.Errorf("asked %q", got)
	}
}

func TestRefreshIsPacedAndStops(t *testing.T) {
	s := publish(t, buildPublished(t, 1))
	db := newDB(t)
	if r := do(t, onFile, db, "indexer", "download", s.root()); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	s.put("/robots.txt", "")
	s.put("/cmarkfind/manifest.json", "not a manifest")
	before := len(s.asked())
	resetWaits()
	r := do(t, onFile, db, "indexer", "refresh")
	if r.code != 65 {
		t.Fatalf("%+v", r)
	}
	if got := s.asked()[before:]; got[0] != "/robots.txt" || len(waited()) != len(got)-1 {
		t.Errorf("asked %q, waits %v", got, waited())
	}
}

func TestDiscoverStoppedExits69AndSaysWhy(t *testing.T) {
	srv := failing(t, map[string]int{"/robots.txt": 500})
	r := do(t, onFile, filepath.Join(t.TempDir(), "x.db"), "discover", srv.URL)
	if r.code != 69 || !strings.Contains(r.errOut, "robots.txt answered HTTP 500") {
		t.Fatalf("%+v", r)
	}
	lines(t, r.out, "site "+srv.URL+"/", "stopped; nothing more was asked")
	srv = failing(t, map[string]int{"/.well-known/bonbon.json": 503})
	r = do(t, onFile, filepath.Join(t.TempDir(), "x.db"), "discover", srv.URL)
	if r.code != 69 {
		t.Fatalf("%+v", r)
	}
	lines(t, r.out, "well-known toc.opml found", "stopped; nothing more was asked")
	if strings.Contains(r.out, "documents ") {
		t.Errorf("a stopped survey makes no estimate:\n%s", r.out)
	}
}

func TestAStoppedOutlineExits69InBuildAndReplace(t *testing.T) {
	for _, status := range []int{429, 503} {
		st := map[string]int{}
		srv := failing(t, st)
		db := dbPath(t)
		if r := do(t, onFile, db, "indexer", "build", srv.URL); r.code != 0 {
			t.Fatalf("%+v", r)
		}
		name := setNames(t, db)[0]
		st["/.well-known/toc.opml"] = status
		defer func() {
			if r := do(t, onFile, db, "search", "badgers"); r.code != 0 || !strings.Contains(r.out, "/a.md") {
				t.Errorf("%d: the held set was lost: %+v", status, r)
			}
		}()
		for verb, arg := range map[string]string{"build": srv.URL, "replace": name} {
			r := do(t, onFile, db, "indexer", verb, arg)
			if r.code != 69 || !strings.Contains(r.errOut, fmt.Sprint(status)) {
				t.Errorf("%s %d: %+v", verb, status, r)
			}
		}
	}
}

func TestAStoppedReplaceOfABuiltSetKeepsIt(t *testing.T) {
	st := map[string]int{}
	srv := failing(t, st)
	db := dbPath(t)
	if r := do(t, onFile, db, "indexer", "build", srv.URL); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	name := setNames(t, db)[0]
	st["/b.md"] = 429
	if r := do(t, onFile, db, "indexer", "replace", name); r.code != 69 {
		t.Fatalf("%+v", r)
	}
	if r := do(t, onFile, db, "search", "badgers"); r.code != 0 || !strings.Contains(r.out, "/b.md") {
		t.Errorf("the held set changed: %+v", r)
	}
}
