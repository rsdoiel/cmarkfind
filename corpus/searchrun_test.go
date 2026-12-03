package corpus

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	pubindex "github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
)

// searches of referenced index sets are paced, those made at the same time
// share the pace, and each is a run of its own.

// publisher serves an index folder, records what is asked and how much at once,
// and answers status for every file when status is set.
type publisher struct {
	files http.Handler
	*httptest.Server
	mu        sync.Mutex
	asked     []string
	status    int
	now, most int
}

func newPublisher(t *testing.T) *publisher {
	t.Helper()
	dir, _ := builtIndex(t, 1)
	p := &publisher{files: http.FileServer(http.Dir(dir))}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.asked = append(p.asked, r.URL.Path)
		p.now++
		p.most = max(p.most, p.now)
		st, files := p.status, p.files
		p.mu.Unlock()
		defer func() { p.mu.Lock(); p.now--; p.mu.Unlock() }()
		time.Sleep(2 * time.Millisecond)
		if st != 0 && r.URL.Path != "/robots.txt" {
			w.WriteHeader(st)
			return
		}
		files.ServeHTTP(w, r)
	}))
	t.Cleanup(p.Close)
	return p
}

// serve publishes generation gen from now on.
func (p *publisher) serve(t *testing.T, gen uint64) {
	t.Helper()
	dir, _ := builtIndex(t, gen)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.files = http.FileServer(http.Dir(dir))
}

func (p *publisher) set(status int) { p.mu.Lock(); p.status = status; p.mu.Unlock() }
func (p *publisher) take() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.asked
	p.asked, p.most = nil, 0
	return a
}
func (p *publisher) atOnce() int      { p.mu.Lock(); defer p.mu.Unlock(); return p.most }
func (p *publisher) manifest() string { return p.URL + "/manifest.json" }

// withReference is a corpus holding a reference to p, reached through opts.
func withReference(t *testing.T, p *publisher, opts fetch.Options) *DB {
	t.Helper()
	db := filledDB(t)
	db.SetClient(pubindex.NewClient(opts))
	if _, err := db.AddRemoteSet(context.Background(), extraName, "reference", p.manifest()); err != nil {
		t.Fatal(err)
	}
	p.take()
	return db
}

func quick() fetch.Options {
	return fetch.Options{Pause: time.Millisecond, Robots: true, StrictRobots: true}
}

func TestEachSearchIsARunOfItsOwn(t *testing.T) {
	ctx := context.Background()
	p := newPublisher(t)
	db := withReference(t, p, quick())
	p.set(429)
	if _, err := db.SearchWith(ctx, "river", SearchOptions{Set: extraName}); !errors.Is(err, fetch.ErrStopped) {
		t.Fatalf("%v", err)
	}
	if got := p.take(); len(got) != 2 || got[0] != "/robots.txt" {
		t.Errorf("the stopped search asked %q", got)
	}
	p.set(0)
	r, err := db.SearchWith(ctx, "river", SearchOptions{Set: extraName})
	if err != nil || len(r.Hits) == 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if got := p.take(); got[0] != "/robots.txt" || slices.Contains(got[1:], "/robots.txt") {
		t.Errorf("asked %q", got)
	}
	if _, err := db.SearchWith(ctx, "river", SearchOptions{Set: extraName}); err != nil {
		t.Fatal(err)
	}
	if got := p.take(); len(got) != 0 {
		t.Errorf("the repeated search asked %q", got)
	}
}

func TestSearchesMadeAtTheSameTimeShareThePace(t *testing.T) {
	p := newPublisher(t)
	db := withReference(t, p, quick())
	var wg sync.WaitGroup
	for _, q := range []string{"river", "otter", "fox", "spring"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := db.SearchWith(context.Background(), q, SearchOptions{Set: extraName}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := p.atOnce(); n != 1 {
		t.Errorf("%d requests at once", n)
	}
}

func TestACorpusGivenNoClientIsPaced(t *testing.T) {
	p := newPublisher(t)
	db := filledDB(t)
	start := time.Now()
	if _, err := db.AddRemoteSet(context.Background(), extraName, "reference", p.manifest()); err != nil {
		t.Fatal(err)
	}
	if got := p.take(); !strings.HasPrefix(strings.Join(got, " "), "/robots.txt ") || time.Since(start) < time.Second {
		t.Errorf("asked %q in %s", got, time.Since(start))
	}
}
