package remote_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rsdoiel/cmarkfind/index"
	"github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
)

// a reference keeps the files its searches fetched, drops those a new manifest
// no longer names, and each search is a run of its own.

// referenced stores the manifest of s in a new folder.
func referenced(t *testing.T, c *remote.Client, s *server) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "ref")
	if _, err := c.StoreManifest(context.Background(), s.manifest(), dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// refSearch searches the reference in dir for q, reading the page of each hit.
func refSearch(c *remote.Client, s *server, dir, q string) (int, error) {
	src, err := c.NewReference(context.Background(), s.manifest(), dir)
	if err != nil {
		return 0, err
	}
	ix, err := index.OpenSource(src)
	if err != nil {
		return 0, err
	}
	n, err := index.ParseQueryFields(q, nil, nil)
	if err != nil {
		return 0, err
	}
	hits, err := ix.Search(n, 0)
	if err != nil {
		return 0, err
	}
	for _, h := range hits {
		if _, err := ix.Fragment(h.Doc); err != nil {
			return 0, err
		}
	}
	return len(hits), nil
}

func plain() *remote.Client { return remote.NewClient(fetcher()) }

func TestARepeatedSearchOfAReferenceAsksForNothing(t *testing.T) {
	s := serve(t, buildIndex(t, 1))
	c := plain()
	dir := referenced(t, c, s)
	if n, err := refSearch(c, s, dir, "tomatoes"); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	first := len(s.requests())
	if n, err := refSearch(plain(), s, dir, "tomatoes"); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if got := s.requests()[first:]; len(got) != 0 {
		t.Errorf("asked again for %q", got)
	}
	for _, f := range names(t, dir) {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f)))
		if err != nil || !index.NamedBy(f, b) {
			t.Errorf("%s is kept wrong: %v", f, err)
		}
	}
}

func TestADamagedFileOfAReferenceIsFetchedAgain(t *testing.T) {
	s := serve(t, buildIndex(t, 1))
	c := plain()
	dir := referenced(t, c, s)
	if _, err := refSearch(c, s, dir, "tomatoes"); err != nil {
		t.Fatal(err)
	}
	bad := names(t, dir)[0]
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(bad)), []byte("damaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := len(s.requests())
	if n, err := refSearch(plain(), s, dir, "tomatoes"); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if got := s.requests()[before:]; !slices.Equal(got, []string{"/cmarkfind/" + bad}) {
		t.Errorf("asked %q", got)
	}
}

func TestAReferenceDropsTheFilesANewManifestNoLongerNames(t *testing.T) {
	s := serve(t, buildIndex(t, 1))
	c := plain()
	dir := referenced(t, c, s)
	if _, err := refSearch(c, s, dir, "tomatoes"); err != nil {
		t.Fatal(err)
	}
	old := names(t, dir)
	next := buildIndex(t, 2, index.Doc{Address: "https://example.org/d.md", Title: "Compost", Body: "Compost feeds tomatoes."})
	s.Server.Config.Handler = serve(t, next).Server.Config.Handler
	t2 := serve(t, next)
	if _, err := c.StoreManifest(context.Background(), t2.manifest(), dir); err != nil {
		t.Fatal(err)
	}
	if n, err := refSearch(c, t2, dir, "tomatoes"); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	published, err := index.Open(next)
	if err != nil {
		t.Fatal(err)
	}
	all, err := published.FileNames()
	if err != nil {
		t.Fatal(err)
	}
	reused := 0
	for _, f := range names(t, dir) {
		if !slices.Contains(all, f) {
			t.Errorf("%s is no longer named and is still kept", f)
		}
		if slices.Contains(old, f) {
			reused++
		}
	}
	if reused == 0 {
		t.Errorf("the pages that did not change were dropped too: %q", names(t, dir))
	}
	for _, r := range t2.requests() {
		if slices.Contains(old, r[len("/cmarkfind/"):]) {
			t.Errorf("%s was fetched twice", r)
		}
	}
}

func TestARunReadsRobotsAgainAndIsNotStopped(t *testing.T) {
	s := serve(t, buildIndex(t, 1))
	withRobots(s, 500, "")
	opts, _ := paced()
	c := remote.NewClient(opts)
	dir := filepath.Join(t.TempDir(), "ref")
	ctx := context.Background()
	if _, err := c.StoreManifest(ctx, s.manifest(), dir); !errors.Is(err, fetch.ErrStopped) {
		t.Fatal(err)
	}
	s.Server.Config.Handler = serve(t, s.dirOf()).Server.Config.Handler
	if _, err := c.StoreManifest(ctx, s.manifest(), dir); !errors.Is(err, fetch.ErrStopped) {
		t.Errorf("the stopped run asked again: %v", err)
	}
	if _, err := c.Run().StoreManifest(ctx, s.manifest(), dir); err != nil {
		t.Error(err)
	}
}

func TestOpenIndexThroughAClientIsPaced(t *testing.T) {
	s := serve(t, buildIndex(t, 1))
	opts, slept := paced()
	ix, err := remote.NewClient(opts).OpenIndex(context.Background(), s.manifest())
	if err != nil {
		t.Fatal(err)
	}
	search(t, ix, "tomatoes")
	reqs := s.requests()
	if reqs[0] != "/robots.txt" || len(slept()) != len(reqs)-1 {
		t.Errorf("requests %q, waits %v", reqs, slept())
	}
}

// a program that keeps an opened index sets what it reads from for each search
type switched struct{ src fs.FS }

func (s *switched) Open(name string) (fs.File, error) { return s.src.Open(name) }

func TestNewSourceGivesAKeptIndexEachRunAtTheSharedPace(t *testing.T) {
	s := serve(t, buildIndex(t, 1))
	opts, slept := paced()
	c := remote.NewClient(opts)
	first, cancel := context.WithCancel(context.Background())
	src, err := c.Run().NewSource(first, s.manifest())
	if err != nil || len(s.requests()) != 0 {
		t.Fatal(err, s.requests())
	}
	kept := &switched{src}
	ix, err := index.OpenSource(kept)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if kept.src, err = c.Run().NewSource(context.Background(), s.manifest()); err != nil {
		t.Fatal(err)
	}
	search(t, ix, "tomatoes")
	reqs := s.requests()
	count := map[string]int{}
	for _, r := range reqs {
		count[r]++
	}
	// a run reads robots.txt again; the manifest is not asked for twice
	if count["/robots.txt"] != 2 || count["/cmarkfind/manifest.json"] != 1 || len(slept()) != len(reqs)-1 {
		t.Errorf("requests %q, waits %v", reqs, slept())
	}
	if _, err := c.NewSource(context.Background(), "ftp://example.org/manifest.json"); !index.IsDataError(err) {
		t.Error(err)
	}
}
