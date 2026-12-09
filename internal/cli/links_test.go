package cli

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// cmarkfind DR-0033: indexer build -name NAME FILE.md reads the pages a
// document links to. Each test server is a host of its own.

// host serves Markdown at every path; the word of a page is its host's tag and
// its path. A test changes what a path answers.
type host struct {
	*httptest.Server
	tag string

	mu     sync.Mutex
	status map[string]int // by path; "*" is every path but robots.txt
	html   map[string]bool
	to     map[string]string // redirects
	robots string
	asked  []string // paths, robots.txt included
}

func newHost(t *testing.T, tag string) *host {
	t.Helper()
	h := &host{tag: tag, status: map[string]int{}, html: map[string]bool{}, to: map[string]string{}}
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		p := r.URL.Path
		h.asked = append(h.asked, p)
		if p == "/robots.txt" {
			if h.robots == "" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, h.robots)
			return
		}
		if to := h.to[p]; to != "" {
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		if s := max(h.status[p], h.status["*"]); s != 0 {
			w.WriteHeader(s)
			return
		}
		if h.html[p] {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<html><body>marmots</body></html>")
			return
		}
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprintf(w, "# %s %s\n\nBadgers of %s dig.\n", h.tag, p, h.tag)
	}))
	t.Cleanup(h.Close)
	return h
}

func (h *host) set(f func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f()
}

// pages is the paths asked, robots.txt left out.
func (h *host) pages() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(h.asked), func(p string) bool { return p == "/robots.txt" })
}

func (h *host) forget() { h.set(func() { h.asked = nil }) }

// linkFile writes a Markdown document that is a list of links to the addresses.
func linkFile(t *testing.T, addrs ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bookmarks.md")
	writeLinks(t, path, addrs...)
	return path
}

func writeLinks(t *testing.T, path string, addrs ...string) {
	t.Helper()
	s := "# Bookmarks\n\n"
	for i, a := range addrs {
		s += fmt.Sprintf("- [link %d](%s) (2026-12-03)\n", i, a)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func buildLinks(t *testing.T, db, file string, more ...string) run {
	t.Helper()
	return do(t, append(append([]string{onFile, db, "indexer", "build", "-name", "bookmarks"}, more...), file)...)
}

func found(t *testing.T, db, word, addr string) bool {
	t.Helper()
	r := do(t, onFile, db, "search-set", "bookmarks", word)
	return r.code == 0 && strings.Contains(r.out, "("+addr+")")
}

func TestBuildFromADocumentReadsEachLinkOnceAndKeepsItsAddress(t *testing.T) {
	a, b := newHost(t, "alpha"), newHost(t, "bravo")
	file := filepath.Join(t.TempDir(), "bookmarks.md")
	doc := fmt.Sprintf(`---
title: reading
---
# Bookmarks

- [one](%[1]s/one.md) (2026-12-03) and again [here](%[1]s/one.md#part)
  - a note with a [reference][r]
- Bar
  - [two](%[2]s/two.md?x=1)

Prose with <%[2]s/auto.md>, an image ![pic](%[1]s/pic.png), [mail](mailto:a@example.org),
[relative](other.md), [anchor](#top) and code `+"`[no](%[1]s/code.md)`"+`.

    [indented](%[1]s/indented.md)

[r]: %[1]s/ref.md
`, a.URL, b.URL)
	if err := os.WriteFile(file, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	db := dbPath(t)
	r := buildLinks(t, db, file)
	if r.code != 0 || !strings.Contains(r.out, "added 4,") {
		t.Fatalf("%+v", r)
	}
	if got, want := a.pages(), []string{"/one.md", "/ref.md"}; !slices.Equal(got, want) {
		t.Errorf("alpha asked %q", got)
	}
	if got, want := b.pages(), []string{"/two.md", "/auto.md"}; !slices.Equal(got, want) {
		t.Errorf("bravo asked %q", got)
	}
	for _, h := range []*host{a, b} {
		if h.asked[0] != "/robots.txt" {
			t.Errorf("%s: robots.txt not first: %q", h.tag, h.asked)
		}
	}
	if !found(t, db, "alpha", a.URL+"/one.md") || !found(t, db, "bravo", b.URL+"/two.md?x=1") {
		t.Error("the pages are not found under their own addresses")
	}
	l := do(t, onFile, db, "list", "bookmarks")
	if l.code != 0 || !strings.Contains(l.out, "source built") || !strings.Contains(l.out, "root "+file) || !strings.Contains(l.out, "pages 4") {
		t.Errorf("%+v", l)
	}
	if r = buildLinks(t, db, file); r.code != 0 || !strings.Contains(r.out, "unchanged 4,") {
		t.Errorf("again: %+v", r)
	}
}

func TestBuildFromADocumentCountsWhatIsNotMarkdownAndWhatRobotsKeepsOut(t *testing.T) {
	a := newHost(t, "alpha")
	a.set(func() {
		a.html["/page.html"] = true
		a.robots = "User-agent: *\nDisallow: /private\n"
		a.status["/gone.md"] = 404
	})
	db := dbPath(t)
	r := buildLinks(t, db, linkFile(t, a.URL+"/ok.md", a.URL+"/page.html", a.URL+"/private/x.md", a.URL+"/gone.md"))
	if r.code != 0 || !strings.Contains(r.out, "added 1,") || !strings.Contains(r.out, "missing 1, failed 0, forbidden 1, skipped 1") {
		t.Fatalf("%+v", r)
	}
	if slices.Contains(a.pages(), "/private/x.md") {
		t.Error("a forbidden page was asked for")
	}
}

func TestBuildFromADocumentDropsOnlyTheHostThatStops(t *testing.T) {
	a, b := newHost(t, "alpha"), newHost(t, "bravo")
	a.set(func() { a.status["/first.md"] = 429 })
	db := dbPath(t)
	r := buildLinks(t, db, linkFile(t, a.URL+"/first.md", b.URL+"/one.md", a.URL+"/second.md", b.URL+"/two.md", a.URL+"/third.md"))
	if r.code != 69 {
		t.Fatalf("%+v", r)
	}
	if got, want := a.pages(), []string{"/first.md"}; !slices.Equal(got, want) {
		t.Errorf("the dropped host was asked %q", got)
	}
	if got, want := b.pages(), []string{"/one.md", "/two.md"}; !slices.Equal(got, want) {
		t.Errorf("the other host was asked %q", got)
	}
	if !strings.Contains(r.out, "added 2,") || !strings.Contains(r.out, "failed 3,") {
		t.Errorf("counts: %q", r.out)
	}
	for _, want := range []string{"failed " + a.URL + "/first.md: ", "429", "failed " + a.URL + "/second.md: not asked", "failed " + a.URL + "/third.md: not asked",
		"dropped host " + strings.TrimPrefix(a.URL, "http://"), "2 links not asked"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("report lacks %q: %q", want, r.out)
		}
	}
	if !found(t, db, "bravo", b.URL+"/two.md") {
		t.Error("the set was not written with the pages that were read")
	}
}

func TestBuildFromADocumentNeverFollowsARedirectOntoADroppedHost(t *testing.T) {
	a, b := newHost(t, "alpha"), newHost(t, "bravo")
	b.set(func() { b.status["/stop.md"] = 503 })
	a.set(func() { a.to["/go.md"] = b.URL + "/after.md" })
	db := dbPath(t)
	r := buildLinks(t, db, linkFile(t, b.URL+"/stop.md", a.URL+"/go.md", a.URL+"/ok.md"))
	if r.code != 69 {
		t.Fatalf("%+v", r)
	}
	if got, want := b.pages(), []string{"/stop.md"}; !slices.Equal(got, want) {
		t.Errorf("the dropped host was asked %q", got)
	}
	if got, want := a.pages(), []string{"/go.md", "/ok.md"}; !slices.Equal(got, want) {
		t.Errorf("the redirecting host is not dropped, yet it was asked %q", got)
	}
}

func TestBuildFromADocumentCountsAStopAgainstTheHostThatGaveItThroughARedirect(t *testing.T) {
	a, b := newHost(t, "alpha"), newHost(t, "bravo")
	b.set(func() { b.status["/busy.md"] = 429 })
	a.set(func() { a.to["/go.md"] = b.URL + "/busy.md" })
	db := dbPath(t)
	r := buildLinks(t, db, linkFile(t, a.URL+"/go.md", a.URL+"/ok.md", b.URL+"/other.md"))
	if r.code != 69 || !strings.Contains(r.out, "dropped host "+strings.TrimPrefix(b.URL, "http://")) {
		t.Fatalf("%+v", r)
	}
	if got, want := a.pages(), []string{"/go.md", "/ok.md"}; !slices.Equal(got, want) {
		t.Errorf("alpha asked %q", got)
	}
	if got, want := b.pages(), []string{"/busy.md"}; !slices.Equal(got, want) {
		t.Errorf("bravo asked %q", got)
	}
}

func TestBuildFromADocumentDropsAHostAfterThreeFailuresInARowCountedPerHost(t *testing.T) {
	a, b := newHost(t, "alpha"), newHost(t, "bravo")
	a.set(func() { a.status["*"] = 500 })
	db := dbPath(t)
	var links []string
	for i := range 4 {
		links = append(links, fmt.Sprintf("%s/%d.md", a.URL, i), fmt.Sprintf("%s/%d.md", b.URL, i))
	}
	r := buildLinks(t, db, linkFile(t, links...))
	if r.code != 69 || !strings.Contains(r.out, "added 4,") || !strings.Contains(r.out, "failed 4,") {
		t.Fatalf("%+v", r)
	}
	if got := a.pages(); len(got) != 3 {
		t.Errorf("asked %q", got)
	}
	if !strings.Contains(r.out, "1 link not asked") {
		t.Errorf("%q", r.out)
	}
}

func TestBuildFromADocumentDropsAHostWhoseRobotsTxtStops(t *testing.T) {
	var asked []string
	var mu sync.Mutex
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.URL.Path)
		w.WriteHeader(500)
	}))
	defer bad.Close()
	b := newHost(t, "bravo")
	db := dbPath(t)
	r := buildLinks(t, db, linkFile(t, bad.URL+"/a.md", bad.URL+"/b.md", b.URL+"/ok.md"))
	if r.code != 69 || !strings.Contains(r.out, "added 1,") || !strings.Contains(r.out, "robots.txt answered HTTP 500") {
		t.Fatalf("%+v", r)
	}
	if !slices.Equal(asked, []string{"/robots.txt"}) {
		t.Errorf("asked %q", asked)
	}
}

func TestBuildFromADocumentReplacesTheSetAndKeepsItWhenNothingCanBeRead(t *testing.T) {
	a, b := newHost(t, "alpha"), newHost(t, "bravo")
	db := dbPath(t)
	file := linkFile(t, a.URL+"/one.md", b.URL+"/two.md")
	if r := buildLinks(t, db, file); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	// one page fails: it is gone until a later build
	b.set(func() { b.status["*"] = 500 })
	if r := buildLinks(t, db, file); r.code != 69 || !strings.Contains(r.out, "gone 1,") {
		t.Fatalf("%+v", r)
	}
	if found(t, db, "bravo", b.URL+"/two.md") || !found(t, db, "alpha", a.URL+"/one.md") {
		t.Error("the set is what this run read")
	}
	// every page fails: the set stays
	a.set(func() { a.status["*"] = 500 })
	r := buildLinks(t, db, file)
	if r.code != 69 || !strings.Contains(r.out, "no page was read: the index set already there is kept") {
		t.Fatalf("%+v", r)
	}
	if !found(t, db, "alpha", a.URL+"/one.md") {
		t.Error("the set was lost")
	}
	// a link taken out of the document is gone after the next build
	a.set(func() { a.status = map[string]int{} })
	b.set(func() { b.status = map[string]int{} })
	buildLinks(t, db, file)
	writeLinks(t, file, a.URL+"/one.md")
	if r := buildLinks(t, db, file); r.code != 0 || !strings.Contains(r.out, "gone 1,") || found(t, db, "bravo", b.URL+"/two.md") {
		t.Errorf("%+v", r)
	}
}

func TestBuildFromADocumentRobotsAllowingNoneRemovesTheSet(t *testing.T) {
	a := newHost(t, "alpha")
	db := dbPath(t)
	file := linkFile(t, a.URL+"/one.md", a.URL+"/two.md")
	buildLinks(t, db, file)
	a.set(func() { a.robots = "User-agent: *\nDisallow: /\n" })
	r := buildLinks(t, db, file)
	if r.code != 1 || !strings.Contains(r.errOut, "robots.txt allows none of the 2 links") || !strings.Contains(r.errOut, "removed") {
		t.Fatalf("%+v", r)
	}
	if l := do(t, onFile, db, "list", "bookmarks"); l.code != 66 {
		t.Errorf("%+v", l)
	}
}

func TestADocumentWithNoLinksRemovesTheSetAndItsName(t *testing.T) {
	a := newHost(t, "alpha")
	db := dbPath(t)
	file := linkFile(t, a.URL+"/one.md")
	buildLinks(t, db, file)
	writeLinks(t, file)
	if r := buildLinks(t, db, file); r.code != 0 || !strings.Contains(r.out, "gone 1,") || !strings.Contains(r.out, "the document has no http or https links") {
		t.Fatalf("%+v", r)
	}
	if l := do(t, onFile, db, "list", "bookmarks"); l.code != 66 {
		t.Errorf("%+v", l)
	}
	if r := buildLinks(t, db, linkFile(t, a.URL+"/two.md")); r.code != 0 {
		t.Errorf("the name is still taken: %+v", r)
	}
}

func TestTheNameOfADocumentSetBelongsToOneFile(t *testing.T) {
	a := newHost(t, "alpha")
	db := dbPath(t)
	first, second := linkFile(t, a.URL+"/one.md"), linkFile(t, a.URL+"/two.md")
	buildLinks(t, db, first)
	if r := buildLinks(t, db, second); r.code != 2 || !strings.Contains(r.errOut, first) {
		t.Errorf("%+v", r)
	}
	if r := do(t, onFile, db, "indexer", "delete", "bookmarks"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := buildLinks(t, db, second); r.code != 0 {
		t.Errorf("after delete: %+v", r)
	}
	// a name that read nothing is not taken
	a.set(func() { a.status["*"] = 500 })
	other := dbPath(t)
	if r := buildLinks(t, other, first); r.code != 69 || !strings.Contains(r.out, "no page was read: no index set was made") {
		t.Fatalf("%+v", r)
	}
	a.set(func() { a.status = map[string]int{} })
	if r := buildLinks(t, other, second); r.code != 0 {
		t.Errorf("%+v", r)
	}
}

func TestReplaceReadsTheDocumentAgain(t *testing.T) {
	a := newHost(t, "alpha")
	db := dbPath(t)
	file := linkFile(t, a.URL+"/one.md")
	buildLinks(t, db, file)
	writeLinks(t, file, a.URL+"/one.md", a.URL+"/two.md")
	a.forget()
	r := do(t, onFile, db, "indexer", "replace", "bookmarks")
	if r.code != 0 || !strings.Contains(r.out, "added 1,") {
		t.Fatalf("%+v", r)
	}
	if got, want := a.pages(), []string{"/one.md", "/two.md"}; !slices.Equal(got, want) {
		t.Errorf("asked %q", got)
	}
	os.Remove(file)
	if r := do(t, onFile, db, "indexer", "replace", "bookmarks"); r.code != 66 {
		t.Errorf("missing file: %+v", r)
	}
	if !found(t, db, "alpha", a.URL+"/one.md") {
		t.Error("the set was lost")
	}
}

func TestBuildFromADocumentOptionsAndRefusals(t *testing.T) {
	a := newHost(t, "alpha")
	db := dbPath(t)
	file := linkFile(t, a.URL+"/one.md", a.URL+"/two.md", a.URL+"/three.md")
	resetWaits()
	r := buildLinks(t, db, file, "-max-pages", "2", "-pause", "3s")
	if r.code != 0 || !strings.Contains(r.out, "added 2,") || !strings.Contains(r.out, "cut short by -max-pages") {
		t.Fatalf("%+v", r)
	}
	if w := waited(); len(w) < 2 || slices.Max(w).Round(time.Second) != 3*time.Second {
		t.Errorf("waits %v", w)
	}
	if r := buildLinks(t, db, file, "-pause", "10ms"); r.code != 2 {
		t.Errorf("pause: %+v", r)
	}
	if r := buildLinks(t, db, filepath.Join(t.TempDir(), "none.md")); r.code != 66 {
		t.Errorf("missing: %+v", r)
	}
	big := filepath.Join(t.TempDir(), "big.md")
	os.WriteFile(big, []byte(strings.Repeat("words ", 1<<21)), 0o644)
	if r := buildLinks(t, dbPath(t), big); r.code != 65 || !strings.Contains(r.errOut, "8 MiB") {
		t.Errorf("too big: %+v", r)
	}
	if r := do(t, onFile, dbPath(t), "indexer", "build", file); r.code != 2 || !strings.Contains(r.errOut, "-name") {
		t.Errorf("a file without -name: %+v", r)
	}
}

func TestBuildFromADocumentShowsProgressAndReportsInJSON(t *testing.T) {
	a := newHost(t, "alpha")
	a.set(func() { a.status["/bad.md"] = 429 })
	file := linkFile(t, a.URL+"/ok.md", a.URL+"/bad.md", a.URL+"/after.md")
	r := buildLinks(t, dbPath(t), file, "-json")
	if r.code != 69 || !strings.Contains(r.errOut, "of 3 pages") {
		t.Fatalf("%+v", r)
	}
	j := parseJSON(t, r.out)
	if j["failed"] != float64(2) || j["listed"] != float64(3) {
		t.Errorf("%v", j)
	}
	f, _ := j["failures"].([]any)
	d, _ := j["dropped_hosts"].([]any)
	if len(f) != 2 || len(d) != 1 {
		t.Fatalf("failures %v dropped %v", f, d)
	}
	if f[0].(map[string]any)["address"] != a.URL+"/bad.md" || d[0].(map[string]any)["host"] != strings.TrimPrefix(a.URL, "http://") {
		t.Errorf("%v %v", f, d)
	}
	if n, _ := d[0].(map[string]any)["not_asked"].([]any); len(n) != 1 || n[0] != a.URL+"/after.md" {
		t.Errorf("%v", d)
	}
}

func TestProgressBeforeTheFirstRequestNamesNoLastRequest(t *testing.T) {
	a := newHost(t, "alpha")
	r := buildLinks(t, dbPath(t), linkFile(t, a.URL+"/one.md"))
	first, _, _ := strings.Cut(r.errOut, "\n")
	if r.code != 0 || first != "cmarkfind: 0 of 1 pages, 0 read, 1 left" {
		t.Errorf("code %d, first line %q", r.code, first)
	}
}

// A 406 says the page has no Markdown to give: skipped (cmarkfind DR-0033 item
// 3), and no sign of a host in difficulty. github.com/OWNER/REPO/issues does.
func TestAPageThatAnswers406IsSkippedAndNeverDropsItsHost(t *testing.T) {
	a := newHost(t, "alpha")
	a.set(func() {
		for _, p := range []string{"/1", "/2", "/3"} {
			a.status[p] = http.StatusNotAcceptable
		}
	})
	r := buildLinks(t, dbPath(t), linkFile(t, a.URL+"/1", a.URL+"/2", a.URL+"/3", a.URL+"/ok.md"))
	if r.code != 0 || !strings.Contains(r.out, "added 1,") || !strings.Contains(r.out, "failed 0, forbidden 0, skipped 3") {
		t.Errorf("%+v", r)
	}
}

// A page in two sets is a hit of each, and each says the set it came from.
func TestAPageInTwoSetsIsTwoHitsEachWithItsOwnSet(t *testing.T) {
	srv := webSite(t)
	db := dbPath(t)
	if r := do(t, onFile, db, "indexer", "build", srv.URL); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	// the name sorts after the site's, and then before it, so that neither order hides a mislabel
	for _, name := range []string{"zz-bookmarks", "bookmarks"} {
		if r := do(t, onFile, db, "indexer", "build", "-name", name, linkFile(t, srv.URL+"/b.md")); r.code != 0 {
			t.Fatalf("%+v", r)
		}
	}
	j := parseJSON(t, do(t, onFile, db, "search", "-json", "badgers").out)
	got := map[string]int{}
	for _, h := range j["hits"].([]any) {
		m := h.(map[string]any)
		if m["address"] == srv.URL+"/b.md" {
			got[fmt.Sprintf("%v %v", m["site"], m["tier"])]++
		}
	}
	want := map[string]int{srv.URL + "/.well-known/toc.opml toc": 1, "bookmarks own": 1, "zz-bookmarks own": 1}
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
