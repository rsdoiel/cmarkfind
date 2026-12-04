package remote_test

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
)

// PL-0006 slice 10 (#11): discover estimates what a build and a download take.
// The clock is fake and the arithmetic is done by hand.

const ms = time.Millisecond

// timed is the options of a survey of a handler whose every request takes
// what took says of its path.
func timed(h *http.Handler, robots bool, took func(path string) time.Duration) fetch.Options {
	var mu sync.Mutex
	now := time.Unix(1000, 0)
	advance := func(d time.Duration) { mu.Lock(); defer mu.Unlock(); now = now.Add(d) }
	next := *h
	*h = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		advance(took(r.URL.Path))
		next.ServeHTTP(w, r)
	})
	return fetch.Options{
		Pause: time.Second, Robots: robots, StrictRobots: true,
		Now:   func() time.Time { mu.Lock(); defer mu.Unlock(); return now },
		Sleep: advance,
	}
}

func steady(string) time.Duration { return 200 * ms }

// outline is a toc.opml of outlines; {host} is the fake's.
func outline(outlines ...string) string {
	return `<?xml version="1.0"?><opml version="2.0"><head/><body>` + strings.Join(outlines, "") + `</body></opml>`
}

func pg(path string, under ...string) string {
	return fmt.Sprintf(`<outline text="%s" url="http://{host}%s">%s</outline>`, path, path, strings.Join(under, ""))
}

func include(path string) string {
	return fmt.Sprintf(`<outline text="%s" type="include" url="http://{host}%s"/>`, path, path)
}

// a page with one under it, a disallowed page, a page listed twice and a page
// of another site
var mixed = outline(pg("/a.md", pg("/b.md")), pg("/private/c.md"), pg("/a.md"),
	`<outline text="e" url="https://elsewhere.example/e.md"/>`)

const slowRules = "User-agent: *\nCrawl-delay: 5\nDisallow: /private/\n"

func estimate(t *testing.T, f *fake, robots bool, took func(string) time.Duration) *remote.Survey {
	t.Helper()
	return inspect(t, timed(&f.Config.Handler, robots, took), f.URL+"/")
}

func check(t *testing.T, name string, got *remote.Cost, want remote.Cost) {
	t.Helper()
	if got == nil {
		t.Errorf("%s: no estimate", name)
		return
	}
	if *got != want {
		t.Errorf("%s: got %+v\nwant %+v", name, *got, want)
	}
}

func TestEstimateOfABuild(t *testing.T) {
	f := newFake(t, map[string]string{"/robots.txt": slowRules, "/.well-known/toc.opml": mixed})
	s := estimate(t, f, true, steady)
	// robots.txt, toc.opml, a and b; 4 × (5s + 200ms)
	check(t, "obeyed", s.Build, remote.Cost{Pages: 2, Requests: 4, Pause: 5 * time.Second, Request: 200 * ms, Time: 20800 * ms})
	if s.NoBuild != "" || s.AsPages != nil || s.Download != nil {
		t.Errorf("%+v", s)
	}
}

func TestEstimateOfABuildWithRobotsOff(t *testing.T) {
	f := newFake(t, map[string]string{"/robots.txt": slowRules, "/.well-known/toc.opml": mixed})
	s := estimate(t, f, false, steady)
	// the disallowed page too, and no Crawl-delay; 5 × (1s + 200ms)
	check(t, "off", s.Build, remote.Cost{Pages: 3, Requests: 5, Pause: time.Second, Request: 200 * ms, Time: 6 * time.Second})
}

// One slow answer does not move the median as it would the mean.
func TestEstimateTakesTheMedianRequestTime(t *testing.T) {
	f := newFake(t, map[string]string{"/.well-known/toc.opml": outline(pg("/a.md"))})
	s := estimate(t, f, true, func(p string) time.Duration {
		if p == "/opensearch.xml" {
			return 30 * time.Second
		}
		return 200 * ms
	})
	check(t, "median", s.Build, remote.Cost{Pages: 1, Requests: 3, Pause: time.Second, Request: 200 * ms, Time: 3600 * ms})
}

// What an include lists is not read, so the count is a lower bound; the include
// is a request all the same.
func TestEstimateOfAnOutlineWithAnIncludeIsALowerBound(t *testing.T) {
	f := newFake(t, map[string]string{"/.well-known/toc.opml": outline(pg("/a.md"), pg("/b.md"), include("/more.opml"),
		`<outline text="x" type="include" url="https://elsewhere.example/toc.opml"/>`)})
	s := estimate(t, f, true, steady)
	check(t, "include", s.Build, remote.Cost{Pages: 2, Requests: 5, Pause: time.Second, Request: 200 * ms, Time: 6 * time.Second, AtLeast: true})
	if f.times("/more.opml") != 0 {
		t.Error("the include was read")
	}
}

// A build reads a toc.opml up to 8 MiB.
func TestSurveyReadsALargeOutline(t *testing.T) {
	big := outline(pg("/a.md"), "<!--"+strings.Repeat("x", 2<<20)+"-->")
	f := newFake(t, map[string]string{"/.well-known/toc.opml": big})
	s := estimate(t, f, true, steady)
	if !wellKnown(t, s, "toc.opml").Found || s.Build == nil || s.Build.Pages != 1 || s.NoBuild != "" {
		t.Errorf("%+v %+v %q", s.WellKnown, s.Build, s.NoBuild)
	}
}

func TestWithNoOutlineASitemapGivesOnlyWhatItsPagesWouldTake(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"none":       {"/sitemap.xml": urlset(10)},
		"unreadable": {"/sitemap.xml": urlset(10), "/.well-known/toc.opml": "<html>no</html>"},
	} {
		f := newFake(t, files)
		s := estimate(t, f, true, steady)
		if s.Build != nil || s.NoBuild == "" {
			t.Errorf("%s: %+v %q", name, s.Build, s.NoBuild)
		}
		check(t, name, s.AsPages, remote.Cost{Pages: 10, Requests: 10, Pause: time.Second, Request: 200 * ms, Time: 12 * time.Second})
	}
	f := newFake(t, map[string]string{"/feed.xml": rss2})
	s := estimate(t, f, true, steady)
	check(t, "feed", s.AsPages, remote.Cost{Pages: 2, Requests: 2, Pause: time.Second, Request: 200 * ms, Time: 2400 * ms, AtLeast: true})
}

func TestARefusedOrStoppedSurveyGivesNoBuildEstimate(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"toc disallowed": {"/robots.txt": "User-agent: *\nDisallow: /.well-known/\n", "/.well-known/toc.opml": outline(pg("/a.md")), "/sitemap.xml": urlset(2)},
		"all disallowed": {"/robots.txt": "User-agent: *\nDisallow: /a.md\n", "/.well-known/toc.opml": outline(pg("/a.md")), "/sitemap.xml": urlset(2)},
		"too slow":       {"/robots.txt": "User-agent: *\nCrawl-delay: 60\n", "/.well-known/toc.opml": outline(pg("/a.md"))},
	} {
		s := estimate(t, newFake(t, files), true, steady)
		if s.Build != nil || s.AsPages != nil || s.NoBuild != "" || s.BuildRefused() == "" {
			t.Errorf("%s: %+v %+v %q", name, s.Build, s.AsPages, s.NoBuild)
		}
	}
	f := newFake(t, map[string]string{"/.well-known/toc.opml": outline(pg("/a.md"))})
	f.status = map[string]int{"/opensearch.xml": 429}
	s, err := remote.Inspect(context.Background(), timed(&f.Config.Handler, true, steady), f.URL+"/")
	if err == nil || s.Build != nil || s.NoBuild != "" {
		t.Errorf("stopped: %v %+v %q", err, s.Build, s.NoBuild)
	}
}

// The download estimate is checked against the requests a download makes.
func TestEstimateOfADownload(t *testing.T) {
	for name, robots := range map[string]bool{"obeyed": true, "off": false} {
		srv := serve(t, buildIndex(t, 3))
		files := srv.Config.Handler
		asked := 0
		srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked++
			if r.URL.Path == "/robots.txt" {
				w.Write([]byte("User-agent: *\nCrawl-delay: 3\n"))
				return
			}
			files.ServeHTTP(w, r)
		})
		opts := timed(&srv.Config.Handler, robots, steady)
		s := inspect(t, opts, srv.URL+"/")
		asked = 0
		c := remote.NewClient(opts)
		found, err := c.Discover(context.Background(), srv.URL+"/")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Mirror(context.Background(), found.Manifest, filepath.Join(t.TempDir(), "copy")); err != nil {
			t.Fatal(err)
		}
		// a Crawl-delay holds for a published index whatever the setting
		each := 3200 * ms
		check(t, name, s.Download, remote.Cost{Pages: found.Pages, Requests: asked, Pause: 3 * time.Second, Request: 200 * ms, Time: time.Duration(asked) * each})
	}
}
