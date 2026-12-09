package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rsdoiel/cmarkfind/corpus"
)

// PL-0006 slice 8 (#9): discover reports what robots.txt says and what that
// means for a build.

const threeEntries = `<opml version="2.0"><head/><body><outline text="a" url="/private/a.md"/><outline text="b" url="/b.md"/><outline text="c" url="https://elsewhere.example/private/c.md"/></body></opml>`

func robotsSite(t *testing.T, robots string) *site {
	s := publish(t, "")
	s.put("/.well-known/toc.opml", threeEntries)
	if robots != "" {
		s.put("/robots.txt", robots)
	}
	return s
}

// createCorpus makes an empty corpus file, which a stored setting needs.
func createCorpus(t *testing.T, db string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		t.Fatal(err)
	}
	d, err := corpus.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
}

// absentLines fails for each start that begins a line of out.
func absentLines(t *testing.T, out string, starts ...string) {
	t.Helper()
	for _, l := range strings.Split(out, "\n") {
		for _, s := range starts {
			if strings.HasPrefix(l, s) {
				t.Errorf("unwanted line %q in\n%s", l, out)
			}
		}
	}
}

func TestDiscoverReportsTheRulesAndTheOutlineEntriesTheyDisallow(t *testing.T) {
	s := robotsSite(t, "User-agent: *\nCrawl-delay: 5\nDisallow: /private/\nDisallow: /tmp/\n")
	r := do(t, onFile, newDB(t), "discover", s.root())
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	lines(t, r.out,
		"robots.txt found",
		"robots.txt crawl-delay 5s",
		"robots.txt disallows /private/",
		"robots.txt disallows /tmp/",
		"toc.opml entries disallowed 1 of 3",
	)
	absentLines(t, r.out, "build refused", "robots.txt is not obeyed")
}

func TestDiscoverSaysThereIsNoRobotsFile(t *testing.T) {
	s := robotsSite(t, "")
	r := do(t, onFile, newDB(t), "discover", s.root())
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	lines(t, r.out, "robots.txt not found")
	absentLines(t, r.out, "robots.txt crawl-delay", "robots.txt disallows", "toc.opml entries disallowed", "build refused")
}

func TestDiscoverShowsTwentyDisallowedPathsAndAllInJSON(t *testing.T) {
	rules := "User-agent: *\n"
	for i := range 23 {
		rules += fmt.Sprintf("Disallow: /p%02d/\n", i)
	}
	s := robotsSite(t, rules)
	db := newDB(t)
	r := do(t, onFile, db, "discover", s.root())
	lines(t, r.out, "robots.txt disallows /p19/", "robots.txt disallows 3 more paths")
	absentLines(t, r.out, "robots.txt disallows /p20/")
	j := parseJSON(t, do(t, onFile, db, "discover", "-json", s.root()).out)
	rb, _ := j["robots"].(map[string]any)
	if d, _ := rb["disallow"].([]any); len(d) != 23 {
		t.Errorf("robots %v", j["robots"])
	}
}

func TestDiscoverSaysWhyABuildWouldBeRefused(t *testing.T) {
	for name, c := range map[string]struct {
		rules string
		want  string
	}{
		"outline":     {"User-agent: *\nDisallow: /.well-known/toc.opml\n", "build refused: robots.txt disallows /.well-known/toc.opml"},
		"crawl delay": {"User-agent: *\nCrawl-delay: 3600\n", "build refused: the Crawl-delay of 1h0m0s is over 30s"},
	} {
		t.Run(name, func(t *testing.T) {
			s := robotsSite(t, c.rules)
			db := newDB(t)
			r := do(t, onFile, db, "discover", s.root())
			if r.code != 1 {
				t.Errorf("%+v", r)
			}
			lines(t, r.out, "robots.txt found", c.want)
			j := parseJSON(t, do(t, onFile, db, "discover", "-json", s.root()).out)
			rb, _ := j["robots"].(map[string]any)
			if got, _ := rb["build_refused"].(string); "build refused: "+got != c.want {
				t.Errorf("robots %v", j["robots"])
			}
		})
	}
}

func TestDiscoverWithRobotsOffReportsTheRulesAndSaysTheyAreNotObeyed(t *testing.T) {
	s := robotsSite(t, "User-agent: *\nCrawl-delay: 3600\nDisallow: /\n")
	db := newDB(t)
	createCorpus(t, db)
	if r := do(t, onFile, db, "indexer", "robots", "off"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	r := do(t, onFile, db, "discover", s.root())
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	lines(t, r.out,
		"robots.txt found",
		"robots.txt is not obeyed (stored setting)",
		"robots.txt crawl-delay 1h0m0s",
		"robots.txt disallows /",
		"toc.opml entries disallowed 2 of 3",
		"well-known toc.opml found",
	)
	absentLines(t, r.out, "build refused")
	j := parseJSON(t, do(t, onFile, db, "discover", "-json", s.root()).out)
	rb, _ := j["robots"].(map[string]any)
	if rb["obeyed"] != false || rb["found"] != true || rb["crawl_delay_seconds"] != float64(3600) || rb["toc_disallowed"] != float64(2) || rb["toc_entries"] != float64(3) {
		t.Errorf("robots %v", rb)
	}
	if d, _ := rb["disallow"].([]any); !slices.Equal(d, []any{"/"}) {
		t.Errorf("disallow %v", d)
	}
}
