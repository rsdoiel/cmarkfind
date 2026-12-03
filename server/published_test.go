package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rsdoiel/cmarkfind/index"
	"github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/cmarkfind/server"
	"github.com/rsdoiel/markdownweb/fetch"
)

// searches that read a published index: waited for, and refused plainly.

// a search that has to fetch a published index's files is waited for: the
// limit on writing a response does not run while the search does.
func TestASearchSlowerThanTheWriteTimeoutIsAnswered(t *testing.T) {
	e := started(t, func(s *server.Server) {
		s.WriteTimeout = 200 * time.Millisecond
		s.BeforeSearch = func() { time.Sleep(600 * time.Millisecond) }
	})
	must(t, e.get("/search?q=tomatoes"), 200)
}

func TestAPublishedIndexUnderALongCrawlDelayIsABadGateway(t *testing.T) {
	dir := t.TempDir()
	docs := []index.Doc{{Address: "https://pub.example/a.md", Title: "Otters", Body: "Otters swim."}}
	if err := index.Build(dir, docs, index.BuildOptions{Generation: 1, Built: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	var slow atomic.Bool
	files := http.FileServer(http.Dir(dir))
	pub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" && slow.Load() {
			w.Write([]byte("User-agent: *\nCrawl-delay: 3600\n"))
			return
		}
		files.ServeHTTP(w, r)
	}))
	t.Cleanup(pub.Close)
	db, _ := mainCorpus(t)
	db.SetClient(remote.NewClient(fetch.Options{Robots: true, StrictRobots: true}))
	const name = "https://pub.example/.well-known/toc.opml"
	if _, err := db.AddRemoteSet(context.Background(), name, "reference", pub.URL+"/manifest.json"); err != nil {
		t.Fatal(err)
	}
	slow.Store(true)
	e := start(t, db, defaults())
	r := must(t, e.get("/search?q=otters&set="+queryEscape(name)), 502)
	if !strings.Contains(r.body, "published index") {
		t.Errorf("%q", r.body)
	}
}

const publishedName = "https://pub.example/.well-known/toc.opml"

// publisher serves a published index; hold, when set, keeps every file request
// waiting until it is closed.
type publisher struct {
	*httptest.Server
	asked atomic.Int64
	hold  atomic.Pointer[chan struct{}]
}

// withPublished is a server over the main corpus and referenced sets of the
// names, all of one published index of otters and tomatoes.
func withPublished(t *testing.T, s server.Settings, names ...string) (*env, *publisher) {
	t.Helper()
	dir := t.TempDir()
	docs := []index.Doc{
		{Address: "https://pub.example/a.md", Title: "Otters", Body: "Otters swim among tomatoes."},
		{Address: "https://pub.example/b.md", Title: "Herons", Body: "Herons wait by the water."},
	}
	if err := index.Build(dir, docs, index.BuildOptions{Generation: 1, Built: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	p := &publisher{}
	files := http.FileServer(http.Dir(dir))
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.asked.Add(1)
		if h := p.hold.Load(); h != nil && r.URL.Path != "/robots.txt" {
			select {
			case <-*h:
			case <-r.Context().Done():
				return
			}
		}
		files.ServeHTTP(w, r)
	}))
	t.Cleanup(p.Close)
	db, _ := mainCorpus(t)
	db.SetClient(remote.NewClient(fetch.Options{Robots: true, StrictRobots: true}))
	for _, n := range names {
		if _, err := db.AddRemoteSet(context.Background(), n, "reference", p.URL+"/manifest.json"); err != nil {
			t.Fatal(err)
		}
	}
	return start(t, db, s), p
}

func TestASearchOfAllSetsFetchesNothingAndSaysWhatItLeftOut(t *testing.T) {
	e, p := withPublished(t, defaults(), publishedName)
	before := p.asked.Load()
	j := jsonOf(t, must(t, e.get("/search.json?q=tomatoes"), 200))
	left, _ := j["leftOut"].([]any)
	if len(left) != 1 || left[0] != publishedName {
		t.Errorf("leftOut %v", j["leftOut"])
	}
	alone := "?q=tomatoes&set=" + queryEscape(publishedName)
	md := must(t, e.get("/search?q=tomatoes"), 200).body
	if !strings.Contains(md, "Not searched") || !strings.Contains(md, "]("+alone+")") {
		t.Errorf("markdown %q", md)
	}
	h := must(t, e.get("/search.html?q=tomatoes"), 200).body
	if !strings.Contains(h, "Not searched") || !strings.Contains(h, strings.ReplaceAll(alone, "&", "&amp;")) {
		t.Errorf("html %q", h)
	}
	if n := p.asked.Load() - before; n != 0 {
		t.Errorf("%d requests", n)
	}
	must(t, e.get("/search"+alone), 200)
	before = p.asked.Load()
	j = jsonOf(t, must(t, e.get("/search.json?q=tomatoes"), 200))
	if _, there := j["leftOut"]; there {
		t.Errorf("still left out: %v", j["leftOut"])
	}
	if n := p.asked.Load() - before; n != 0 {
		t.Errorf("%d requests", n)
	}
}

func TestSearchesThatFetchNeverTakeThePlacesOfThoseThatDoNot(t *testing.T) {
	s := defaults()
	s.Concurrency = 1
	names := []string{publishedName, "https://two.example/.well-known/toc.opml", "https://three.example/.well-known/toc.opml", "https://kept.example/.well-known/toc.opml"}
	e, p := withPublished(t, s, names...)
	one := func(q, set string) string { return "/search?q=" + q + "&set=" + queryEscape(set) }
	must(t, e.get(one("herons", names[3])), 200) // its files for herons are kept
	hold := make(chan struct{})
	p.hold.Store(&hold)
	var release sync.Once
	free := func() { release.Do(func() { close(hold) }) }
	defer free()

	done := make(chan int, 2)
	for _, n := range names[:2] {
		before := p.asked.Load()
		go func() { done <- e.get(one("herons", n)).status }()
		for i := 0; p.asked.Load() == before && n == names[0]; i++ { // the first is fetching
			if i > 500 {
				t.Fatal("the search never fetched")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	time.Sleep(200 * time.Millisecond) // the second waits its turn at the same host
	began := time.Now()
	must(t, e.get("/search?q=tomatoes"), 200)         // all sets
	must(t, e.get(one("herons", names[3])), 200)      // a referenced set with its files kept
	r := must(t, e.get(one("herons", names[2])), 503) // a third that has to fetch
	if r.header.Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	if d := time.Since(began); d > 2*time.Second {
		t.Errorf("held up for %s", d)
	}
	free()
	for range 2 {
		if st := <-done; st != 200 {
			t.Errorf("a fetching search answered %d", st)
		}
	}
}
