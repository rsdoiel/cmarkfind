package remote_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
)

// PL-0006 slice 3 (DR-0025): discover behaves toward a site as a build does.
// One fetcher reads robots.txt first and once, obeys it, pauses, and asks less.

// polite is the options of a polite survey with a fake clock; slept is the sum
// of the waits.
func polite(robots bool) (fetch.Options, func() []time.Duration) {
	var mu sync.Mutex
	now := time.Unix(1000, 0)
	var slept []time.Duration
	return fetch.Options{
		Pause: time.Second, Robots: robots,
		Now: func() time.Time { mu.Lock(); defer mu.Unlock(); return now },
		Sleep: func(d time.Duration) {
			mu.Lock()
			defer mu.Unlock()
			now = now.Add(d)
			slept = append(slept, d)
		},
	}, func() []time.Duration {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(slept)
	}
}

func inspect(t *testing.T, opts fetch.Options, addr string) *remote.Survey {
	t.Helper()
	s, err := remote.Inspect(context.Background(), opts, addr)
	if err != nil {
		t.Fatalf("survey: %v", err)
	}
	return s
}

func (f *fake) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

func wellKnown(t *testing.T, s *remote.Survey, name string) remote.WellKnownFile {
	t.Helper()
	for _, w := range s.WellKnown {
		if w.Name == name {
			return w
		}
	}
	t.Fatalf("no %s in %+v", name, s.WellKnown)
	return remote.WellKnownFile{}
}

func TestPoliteSurveyAsksRobotsFirstEachAddressOnceAndNoGuessedFeeds(t *testing.T) {
	f := newFake(t, map[string]string{"/blog/.well-known/toc.opml": opml3})
	opts, slept := polite(true)
	s := inspect(t, opts, f.URL+"/blog/")
	want := []string{
		"/robots.txt",
		"/blog/.well-known/cmarkfind.json",
		"/blog/cmarkfind/manifest.json",
		"/blog/.well-known/toc.opml",
		"/blog/.well-known/bonbon.json",
		"/blog/",
		"/blog/opensearch.xml",
		"/blog/sitemap.xml", "/blog/sitemap.xml.gz", "/sitemap.xml", "/sitemap.xml.gz",
	}
	if got := f.requests(); !slices.Equal(got, want) {
		t.Errorf("asked\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	w := slept()
	if len(w) != len(want)-1 {
		t.Errorf("%d waits for %d requests: %v", len(w), len(want), w)
	}
	for _, d := range w {
		if d != time.Second {
			t.Errorf("waited %s", d)
		}
	}
	if len(s.NotAsked) != 0 || s.Blocked() || s.Documents.Source != "toc.opml" {
		t.Errorf("%+v", s)
	}
}

func TestGuessedFeedNamesAreAskedOnlyWithoutAnotherSource(t *testing.T) {
	f := newFake(t, map[string]string{})
	inspect(t, fetch.Options{}, f.URL+"/")
	if f.times("/feed.xml") != 1 || f.times("/feed.json") != 1 {
		t.Errorf("nothing else: the feeds are guessed: %q", f.requests())
	}
	g := newFake(t, map[string]string{"/sitemap.xml": urlset(2)})
	inspect(t, fetch.Options{}, g.URL+"/")
	if g.times("/feed.xml") != 0 {
		t.Errorf("a sitemap counts documents: %q", g.requests())
	}
	e := newFake(t, map[string]string{"/.well-known/toc.opml": `<opml version="2.0"><head/><body/></opml>`})
	inspect(t, fetch.Options{}, e.URL+"/")
	if e.times("/feed.xml") != 1 {
		t.Errorf("an empty outline is no source: %q", e.requests())
	}
	l := newFake(t, map[string]string{"/.well-known/toc.opml": opml3, "/": `<link rel="alternate" type="application/rss+xml" href="/news.rss">`, "/news.rss": rss2})
	if s := inspect(t, fetch.Options{}, l.URL+"/"); len(s.Feeds) != 1 {
		t.Errorf("a linked feed is still read: %+v", s.Feeds)
	}
}

func TestDisallowedWellKnownFolderIsNotAskedAndBlocksTheBuild(t *testing.T) {
	f := newFake(t, map[string]string{
		"/robots.txt":           "User-agent: *\nDisallow: /.well-known/\n",
		"/.well-known/toc.opml": opml3,
		"/sitemap.xml":          urlset(2),
	})
	opts, _ := polite(true)
	s := inspect(t, opts, f.URL+"/")
	if f.times("/.well-known/toc.opml") != 0 || f.times("/.well-known/bonbon.json") != 0 {
		t.Errorf("asked a disallowed path: %q", f.requests())
	}
	if f.times("/.well-known/cmarkfind.json") != 1 {
		t.Errorf("cmarkfind.json is read whatever robots.txt says: %q", f.requests())
	}
	if w := wellKnown(t, s, "toc.opml"); !w.NotAsked || w.Found {
		t.Errorf("%+v", w)
	}
	if w := wellKnown(t, s, "cmarkfind.json"); w.NotAsked {
		t.Errorf("%+v", w)
	}
	if !s.Blocked() || s.Nothing() {
		t.Errorf("blocked, with a sitemap to report: %+v", s)
	}
}

func TestAPublishedIndexIsReadWhateverRobotsSays(t *testing.T) {
	srv := serve(t, buildIndex(t, 3))
	files := srv.Config.Handler
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.Write([]byte("User-agent: *\nDisallow: /\n"))
			return
		}
		files.ServeHTTP(w, r)
	})
	opts, _ := polite(true)
	s := inspect(t, opts, srv.URL+"/")
	if s.Index == nil || s.Index.Generation != 3 || s.Blocked() || s.Nothing() {
		t.Fatalf("%+v", s)
	}
	for _, a := range []string{"/", "/opensearch.xml", "/sitemap.xml", "/feed.xml"} {
		if !slices.Contains(s.NotAsked, srv.URL+a) {
			t.Errorf("%s is not listed as not asked: %q", a, s.NotAsked)
		}
	}
}

func TestRobotsOffAsksEverythingAndKeepsTheRules(t *testing.T) {
	f := newFake(t, map[string]string{"/robots.txt": "User-agent: *\nDisallow: /\nCrawl-delay: 9\n", "/.well-known/toc.opml": opml3})
	opts, slept := polite(false)
	s := inspect(t, opts, f.URL+"/")
	if f.times("/.well-known/toc.opml") != 1 || f.times("/robots.txt") != 1 || len(s.NotAsked) != 0 || s.Blocked() {
		t.Errorf("%q %+v", f.requests(), s)
	}
	if s.Robots == nil || !slices.Equal(s.Robots.Disallow, []string{"/"}) {
		t.Errorf("rules %+v", s.Robots)
	}
	if slices.Max(slept()) != time.Second {
		t.Errorf("waits %v", slept())
	}
}

func TestACrawlDelayRaisesThePause(t *testing.T) {
	f := newFake(t, map[string]string{"/robots.txt": "User-agent: *\nCrawl-delay: 5\n", "/.well-known/toc.opml": opml3})
	opts, slept := polite(true)
	var told *fetch.Rules
	if _, err := remote.Inspect(context.Background(), opts, f.URL+"/", func(r *fetch.Rules) {
		told = r
		if len(f.requests()) != 1 {
			t.Errorf("the rules are told before the next request: %q", f.requests())
		}
	}); err != nil {
		t.Fatal(err)
	}
	if told == nil || told.CrawlDelay != 5*time.Second {
		t.Errorf("told %+v", told)
	}
	for _, d := range slept() {
		if d != 5*time.Second {
			t.Errorf("waits %v", slept())
		}
	}
}

func TestACrawlDelayOverTheBoundAsksNothingElse(t *testing.T) {
	f := newFake(t, map[string]string{"/robots.txt": "User-agent: *\nCrawl-delay: 3600\n", "/.well-known/toc.opml": opml3})
	opts, slept := polite(true)
	s := inspect(t, opts, f.URL+"/")
	if got := f.requests(); !slices.Equal(got, []string{"/robots.txt"}) {
		t.Errorf("asked %q", got)
	}
	if !s.TooSlow || !s.Blocked() || len(slept()) != 0 {
		t.Errorf("%+v waits %v", s, slept())
	}
	opts, _ = polite(false)
	if s := inspect(t, opts, f.URL+"/"); s.TooSlow || s.Blocked() {
		t.Errorf("robots off: %+v", s)
	}
}

func TestRobotsAnsweredWithAServerErrorForbidsEverythingButThePointerAndManifest(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(503)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	opts, _ := polite(true)
	s := inspect(t, opts, srv.URL+"/")
	mu.Lock()
	defer mu.Unlock()
	if want := []string{"/robots.txt", "/.well-known/cmarkfind.json", "/cmarkfind/manifest.json"}; !slices.Equal(asked, want) {
		t.Errorf("asked %q", asked)
	}
	if !s.Blocked() || s.Robots == nil || !s.Robots.AllForbidden {
		t.Errorf("%+v", s)
	}
}

func TestDisallowedSitemapsAreNotAskedAndNotCalledUnreadable(t *testing.T) {
	f := newFake(t, map[string]string{"/robots.txt": "User-agent: *\nDisallow: /secret/\nSitemap: /secret/map.xml\nSitemap: /index.xml\n"})
	f.set("/index.xml", sitemapIndex(f.URL+"/open.xml", f.URL+"/secret/child.xml"))
	f.set("/open.xml", locs(f.URL+"/", 2))
	opts, _ := polite(true)
	s := inspect(t, opts, f.URL+"/")
	if len(s.Sitemaps) != 1 || s.Sitemaps[0].Count != 2 || !s.Sitemaps[0].AtLeast || s.Sitemaps[0].Problem != "" {
		t.Errorf("sitemaps %+v", s.Sitemaps)
	}
	for _, a := range []string{"/secret/map.xml", "/secret/child.xml"} {
		if f.times(a) != 0 || !slices.Contains(s.NotAsked, f.URL+a) {
			t.Errorf("%s: asked %d, not asked %q", a, f.times(a), s.NotAsked)
		}
	}
	if !s.Documents.AtLeast {
		t.Errorf("documents %+v", s.Documents)
	}
}
