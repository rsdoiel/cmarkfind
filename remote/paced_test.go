package remote_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
)

// a published index is read at the site's
// pace, and the site's answers stop a run.

// paced is the options of a download with a fake clock.
func paced() (fetch.Options, func() []time.Duration) {
	opts, slept := polite(true)
	opts.StrictRobots = true
	return opts, slept
}

// withRobots gives a server a robots.txt and lets over replace other answers.
func withRobots(s *server, status int, body string) {
	next := s.Server.Config.Handler
	s.Server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			s.mu.Lock()
			s.reqs = append(s.reqs, "/robots.txt")
			s.mu.Unlock()
			w.WriteHeader(status)
			w.Write([]byte(body))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func TestADownloadReadsRobotsFirstOnceAndPausesBeforeEveryFile(t *testing.T) {
	s := serve(t, buildIndex(t, 1))
	withRobots(s, 200, "User-agent: *\nDisallow: /\n") // a published index is not subject to it
	opts, slept := paced()
	c := remote.NewClient(opts)
	var planned int
	var plannedPause time.Duration
	c.Plan = func(_ string, files int, pause time.Duration) {
		planned, plannedPause = files, pause
		if n := len(s.requests()); n != 2 { // robots.txt and the manifest, asked for once
			t.Errorf("the plan comes before the files: %d requests", n)
		}
	}
	ctx := context.Background()
	if _, err := c.Discover(ctx, s.manifest()); err != nil {
		t.Fatal(err)
	}
	rep, err := c.Mirror(ctx, s.manifest(), filepath.Join(t.TempDir(), "m"))
	if err != nil || !rep.Changed {
		t.Fatalf("%+v %v", rep, err)
	}
	reqs := s.requests()
	if reqs[0] != "/robots.txt" || slices.Index(reqs[1:], "/robots.txt") >= 0 {
		t.Errorf("requests %q", reqs)
	}
	if w := slept(); len(w) != len(reqs)-1 || slices.Min(w) != time.Second {
		t.Errorf("%d requests, waits %v", len(reqs), w)
	}
	if planned != len(reqs)-2 || plannedPause != time.Second {
		t.Errorf("planned %d files at %s, fetched %d", planned, plannedPause, len(reqs)-2)
	}
}

func TestALongCrawlDelayRefusesAPublishedIndex(t *testing.T) {
	s := serve(t, buildIndex(t, 1))
	withRobots(s, 200, "User-agent: *\nCrawl-delay: 31\n")
	opts, _ := paced()
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "m")
	c := remote.NewClient(opts)
	_, err := c.Discover(ctx, s.manifest())
	_, merr := c.Mirror(ctx, s.manifest(), dir)
	_, serr := c.StoreManifest(ctx, s.manifest(), dir)
	for _, e := range []error{err, merr, serr} {
		if !errors.Is(e, fetch.ErrForbidden) || !strings.Contains(e.Error(), "31s") {
			t.Errorf("err %v", e)
		}
	}
	if got := s.requests(); !slices.Equal(got, []string{"/robots.txt"}) {
		t.Errorf("requests %q", got)
	}
}

func TestACrawlDelayPacesADownload(t *testing.T) {
	s := serve(t, buildIndex(t, 1))
	withRobots(s, 200, "User-agent: *\nCrawl-delay: 4\n")
	opts, slept := paced()
	if _, err := remote.NewClient(opts).Mirror(context.Background(), s.manifest(), filepath.Join(t.TempDir(), "m")); err != nil {
		t.Fatal(err)
	}
	if w := slept(); slices.Min(w) != 4*time.Second {
		t.Errorf("waits %v", w)
	}
}

func TestA429OnAFileStopsTheRunAndLeavesTheHeldMirror(t *testing.T) {
	s := serve(t, buildIndex(t, 1))
	opts, _ := paced()
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "m")
	if _, err := remote.NewClient(opts).Mirror(ctx, s.manifest(), dir); err != nil {
		t.Fatal(err)
	}
	s.dir = buildIndex(t, 2)
	s2 := serve(t, s.dir)
	n := 0
	s2.over = func(w http.ResponseWriter, r *http.Request, rel string) bool {
		if rel == "manifest.json" {
			return false
		}
		n++
		w.WriteHeader(429)
		return true
	}
	c := remote.NewClient(opts)
	_, err := c.Mirror(ctx, s2.manifest(), dir)
	var stop *fetch.StopError
	if !errors.As(err, &stop) || stop.Status != 429 || !errors.Is(err, fetch.ErrUnavailable) {
		t.Fatalf("err %v", err)
	}
	if n != 1 {
		t.Errorf("%d files asked after a 429", n)
	}
	before := len(s2.requests())
	if _, err := c.Mirror(ctx, s2.manifest(), filepath.Join(t.TempDir(), "other")); !errors.Is(err, fetch.ErrStopped) {
		t.Errorf("a stopped host: %v", err)
	}
	if len(s2.requests()) != before {
		t.Errorf("the stopped host was asked again: %q", s2.requests()[before:])
	}
	if g, err := heldAt(dir); err != nil || g != 1 {
		t.Errorf("held generation %d %v", g, err)
	}
}

func TestARobotsErrorStopsADownload(t *testing.T) {
	s := serve(t, buildIndex(t, 1))
	withRobots(s, 500, "")
	opts, _ := paced()
	_, err := remote.NewClient(opts).Mirror(context.Background(), s.manifest(), filepath.Join(t.TempDir(), "m"))
	if !errors.Is(err, fetch.ErrStopped) || len(s.requests()) != 1 {
		t.Fatalf("err %v requests %q", err, s.requests())
	}
}

// statuses serves a site where paths answer a status; others are 404.
func statuses(t *testing.T, st map[string]int) *fake {
	f := newFake(t, map[string]string{})
	f.status = st
	return f
}

func TestDiscoverReadsA403OnAGuessedAddressAsNotThere(t *testing.T) {
	st := map[string]int{}
	for _, p := range []string{"/.well-known/cmarkfind.json", "/cmarkfind/manifest.json", "/.well-known/toc.opml", "/.well-known/bonbon.json", "/", "/opensearch.xml", "/sitemap.xml", "/sitemap.xml.gz", "/feed.xml", "/rss.xml", "/atom.xml", "/index.xml", "/feed.json"} {
		st[p] = 403
	}
	f := statuses(t, st)
	opts, _ := paced()
	s := inspect(t, opts, f.URL+"/")
	if !s.Nothing() || len(f.requests()) != 14 {
		t.Errorf("%+v requests %q", s, f.requests())
	}
}

func TestDiscoverStopsAtA429(t *testing.T) {
	f := statuses(t, map[string]int{"/.well-known/toc.opml": 429})
	opts, _ := paced()
	s, err := remote.Inspect(context.Background(), opts, f.URL+"/")
	if !errors.Is(err, fetch.ErrStopped) || s == nil {
		t.Fatalf("%+v %v", s, err)
	}
	if got := f.requests(); got[len(got)-1] != "/.well-known/toc.opml" {
		t.Errorf("asked after the 429: %q", got)
	}
	for _, w := range s.WellKnown {
		if w.Name != "cmarkfind.json" {
			t.Errorf("%s is reported though it was not answered", w.Name)
		}
	}
}

func TestDiscoverStopsAfterThreeFailuresInARow(t *testing.T) {
	f := statuses(t, map[string]int{"/.well-known/toc.opml": 500, "/.well-known/bonbon.json": 502, "/": 500})
	opts, _ := paced()
	_, err := remote.Inspect(context.Background(), opts, f.URL+"/")
	if !errors.Is(err, fetch.ErrStopped) || !strings.Contains(err.Error(), "3 failures in a row") {
		t.Fatalf("err %v", err)
	}
	if got := f.requests(); got[len(got)-1] != "/" {
		t.Errorf("asked %q", got)
	}
	g := statuses(t, map[string]int{"/.well-known/cmarkfind.json": 500, "/.well-known/toc.opml": 500, "/": 500, "/opensearch.xml": 500})
	opts, _ = paced()
	if _, err := remote.Inspect(context.Background(), opts, g.URL+"/"); err != nil {
		t.Errorf("a 404 between failures starts the count again: %v (%q)", err, g.requests())
	}
}

func TestDiscoverAsksNothingAfterAStoppingRobots(t *testing.T) {
	f := statuses(t, map[string]int{"/robots.txt": 500})
	opts, _ := paced()
	s, err := remote.Inspect(context.Background(), opts, f.URL+"/")
	if !errors.Is(err, fetch.ErrStopped) || s == nil || len(f.requests()) != 1 {
		t.Fatalf("%+v %v %q", s, err, f.requests())
	}
}

// What else a program asks of a site goes at the same pace, under the same rules.
func TestTheClientsFetcherSharesItsPaceAndRobots(t *testing.T) {
	s := serve(t, buildIndex(t, 1))
	withRobots(s, 200, "User-agent: *\nDisallow: /private\n")
	opts, slept := paced()
	c := remote.NewClient(opts)
	ctx := context.Background()
	if _, err := c.Discover(ctx, s.manifest()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Fetcher().Get(ctx, s.URL+"/other", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Fetcher().Get(ctx, s.URL+"/private", ""); !errors.Is(err, fetch.ErrForbidden) {
		t.Errorf("a disallowed address: %v", err)
	}
	reqs := s.requests()
	if reqs[0] != "/robots.txt" || slices.Index(reqs[1:], "/robots.txt") >= 0 {
		t.Errorf("requests %q", reqs)
	}
	if w := slept(); len(w) != len(reqs)-1 {
		t.Errorf("%d requests %q, waits %v", len(reqs), reqs, w)
	}
}
