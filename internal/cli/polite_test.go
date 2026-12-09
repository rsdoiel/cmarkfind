package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rsdoiel/cmarkfind/corpus"
)

// the discover verb is polite, reads the stored
// settings without touching the file, and says what it did not ask for.

// waits records the pauses of discover; no test sleeps through them.
var waits struct {
	sync.Mutex
	d []time.Duration
}

func init() {
	pauseSleep = func(d time.Duration) {
		waits.Lock()
		defer waits.Unlock()
		waits.d = append(waits.d, d)
	}
}

func resetWaits() { waits.Lock(); defer waits.Unlock(); waits.d = nil }

func waited() []time.Duration { waits.Lock(); defer waits.Unlock(); return slices.Clone(waits.d) }

const oneOutline = `<opml version="2.0"><head/><body><outline text="a" url="https://example.org/a.md"/></body></opml>`

func (s *site) asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.reqs)
}

func lines(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains("\n"+out, "\n"+w+"\n") {
			t.Errorf("no line %q in\n%s", w, out)
		}
	}
}

func TestDiscoverPausesSaysSoAndMakesNoIndexFile(t *testing.T) {
	s := publish(t, "")
	s.put("/.well-known/toc.opml", oneOutline)
	db := filepath.Join(t.TempDir(), "none.db")
	resetWaits()
	r := do(t, onFile, db, "discover", s.root())
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.errOut, "cmarkfind: waiting at least 1s between requests\n") {
		t.Errorf("stderr %q", r.errOut)
	}
	if n := len(s.asked()); len(waited()) < n-1 || n < 5 {
		t.Errorf("%d requests, %d waits", n, len(waited()))
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Errorf("the index file was made: %v", err)
	}
}

func TestDiscoverBlockedByRobotsPrintsTheReportAndExits1(t *testing.T) {
	s := publish(t, "")
	s.put("/robots.txt", "User-agent: *\nDisallow: /\n")
	s.put("/.well-known/toc.opml", oneOutline)
	r := do(t, onFile, newDB(t), "discover", s.root())
	if r.code != 1 {
		t.Fatalf("%+v", r)
	}
	lines(t, r.out,
		"site "+s.root(),
		"well-known toc.opml not asked (robots.txt)",
		"well-known cmarkfind.json not found",
		"index none",
		"not asked (robots.txt) "+s.root(),
		"documents unknown")
	if !strings.Contains(r.errOut, "robots.txt of "+s.root()+" allows no way to build") {
		t.Errorf("stderr %q", r.errOut)
	}
	if got := s.asked(); !slices.Equal(got, []string{"/robots.txt", "/.well-known/cmarkfind.json", "/cmarkfind/manifest.json"}) {
		t.Errorf("asked %q", got)
	}

	r = do(t, onFile, newDB(t), "discover", "-json", s.root())
	first, rest, _ := strings.Cut(r.out, "\n")
	m := parseJSON(t, first)
	if r.code != 1 || m["blocked"] != true || !strings.Contains(rest, `"code":1`) {
		t.Fatalf("%+v", r)
	}
	if na, _ := m["not_asked"].([]any); !slices.Contains(na, any(s.root())) {
		t.Errorf("not_asked %v", m["not_asked"])
	}
	wk := m["well_known"].([]any)[0].(map[string]any)
	if wk["not_asked"] != true || wk["found"] != false {
		t.Errorf("%v", wk)
	}
}

func TestDiscoverWithACrawlDelayOverTheBoundReportsOnlyThat(t *testing.T) {
	s := publish(t, "")
	s.put("/robots.txt", "User-agent: *\nCrawl-delay: 3600\n")
	r := do(t, onFile, newDB(t), "discover", s.root())
	if r.code != 1 {
		t.Fatalf("%+v", r)
	}
	if want := "site " + s.root() + "\nrobots.txt found\nrobots.txt crawl-delay 1h0m0s\nbuild refused: the Crawl-delay of 1h0m0s is over 30s\nrobots.txt asks for a Crawl-delay of 1h0m0s, longer than a build or download waits; nothing else was asked\n"; r.out != want {
		t.Errorf("out %q", r.out)
	}
}

func TestDiscoverUsesTheStoredSettings(t *testing.T) {
	s := publish(t, "")
	s.put("/robots.txt", "User-agent: me\nDisallow: /\n")
	s.put("/.well-known/toc.opml", oneOutline)
	db := newDB(t)
	os.MkdirAll(filepath.Dir(db), 0o755)
	d, err := corpus.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	if r := do(t, onFile, db, "indexer", "user-agent", "me/1"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := do(t, onFile, db, "discover", s.root()); r.code != 1 {
		t.Errorf("the group of the stored user agent applies: %+v", r)
	}
	if r := do(t, onFile, db, "indexer", "robots", "off"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	r := do(t, onFile, db, "discover", s.root())
	if r.code != 0 || !strings.Contains(r.errOut, "robots.txt is not obeyed (stored setting)") {
		t.Errorf("%+v", r)
	}
	lines(t, r.out, "well-known toc.opml found")
}

func TestDiscoverWarnsAboutAnUnreadableIndexFileAndUsesTheDefaults(t *testing.T) {
	s := publish(t, "")
	s.put("/.well-known/toc.opml", oneOutline)
	db := filepath.Join(t.TempDir(), "bad.db")
	os.WriteFile(db, []byte(strings.Repeat("not a database ", 20)), 0o644)
	r := do(t, onFile, db, "discover", s.root())
	if r.code != 0 || !strings.Contains(r.errOut, "cmarkfind: warning: cannot read the settings in "+db) {
		t.Errorf("%+v", r)
	}
}
