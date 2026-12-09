package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// cmarkfind PL-0004 slice 5: robots and user-agent are settings in the corpus
// file, set with indexer robots and indexer user-agent; indexer build has no option for them.

func TestRobotsAndUserAgentAreIndexerSettingsWithDefaults(t *testing.T) {
	db := filled(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"robots"}, "robots on (default)"},
		{[]string{"user-agent"}, "user-agent cmarkfind/"},
	} {
		if r := do(t, append([]string{onFile, db, "indexer"}, c.args...)...); r.code != 0 || !strings.Contains(r.out, c.want) {
			t.Errorf("indexer %v: %+v, want %q", c.args, r, c.want)
		}
	}
	if r := do(t, onFile, db, "indexer", "robots", "off"); r.code != 0 || !strings.Contains(r.out, "robots off (stored)") {
		t.Fatalf("%+v", r)
	}
	if r := do(t, onFile, db, "indexer", "user-agent", "mybot/1.0"); r.code != 0 || !strings.Contains(r.out, "user-agent mybot/1.0 (stored)") {
		t.Fatalf("%+v", r)
	}
	if r := do(t, onFile, db, "indexer", "robots"); !strings.Contains(r.out, "robots off (stored)") {
		t.Errorf("show after set: %+v", r)
	}
	j := parseJSON(t, do(t, onFile, db, "-json", "indexer", "robots").out)
	if j["value"] != false || j["stored"] != true {
		t.Errorf("robots json %v", j)
	}
	do(t, onFile, db, "indexer", "robots", "default")
	do(t, onFile, db, "indexer", "user-agent", "default")
	if r := do(t, onFile, db, "indexer", "robots"); !strings.Contains(r.out, "robots on (default)") {
		t.Errorf("after default: %+v", r)
	}
}

// They are the indexer's, not the server's: the server has no such settings.
func TestRobotsAndUserAgentAreNotServerSettings(t *testing.T) {
	db := filled(t)
	for _, name := range []string{"robots", "user-agent"} {
		serverIs(t, name+": off")
		if r := do(t, onFile, db, "server", "show"); r.code != 78 {
			t.Errorf("server.%s: %+v, want exit 78", name, r)
		}
		serverIs(t)
	}
	if r := do(t, onFile, db, "server", "show"); strings.Contains(r.out, "robots") || strings.Contains(r.out, "user-agent") {
		t.Errorf("server show lists them:\n%s", r.out)
	}
}

func TestBadRobotsAndUserAgentValuesAreUsageErrors(t *testing.T) {
	db := filled(t)
	for _, c := range [][]string{
		{"robots", "maybe"},
		{"robots", "on", "off"},
		{"user-agent", ""},
		{"user-agent", "two\nlines"},
		{"user-agent", strings.Repeat("x", 300)},
		{"user-agent", "a", "b"},
	} {
		if r := do(t, append([]string{onFile, db, "indexer"}, c...)...); r.code != 2 {
			t.Errorf("%q: %+v", c, r)
		}
	}
}

func TestIndexerBuildHasNoRobotsUserAgentSiteURLOrDepthOption(t *testing.T) {
	for _, flag := range [][]string{{"-robots=false"}, {"-user-agent", "x"}, {"-site-url", "https://example.org"}, {"-depth", "2"}} {
		args := append(append([]string{onFile, dbPath(t), "indexer", "build"}, flag...), localSite(t))
		if r := do(t, args...); r.code != 2 {
			t.Errorf("%v: %+v, want exit 2", flag, r)
		}
	}
	if r := do(t, onFile, dbPath(t), "indexer", "build", localSite(t), "https://example.org", "extra"); r.code != 2 {
		t.Errorf("three arguments: %+v", r)
	}
}

// A web build reads the stored settings: robots.txt is obeyed unless robots is
// off, and the stored user-agent is sent.
func TestAWebBuildUsesTheStoredRobotsAndUserAgent(t *testing.T) {
	var mu sync.Mutex
	agents := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		agents[r.Header.Get("User-Agent")] = true
		mu.Unlock()
		switch r.URL.Path {
		case "/robots.txt":
			fmt.Fprint(w, "User-agent: *\nDisallow: /a.md\n")
		case "/.well-known/toc.opml":
			fmt.Fprintf(w, `<opml version="2.0"><head/><body><outline text="a" url="http://%[1]s/a.md"/><outline text="b" url="http://%[1]s/b.md"/></body></opml>`, r.Host)
		case "/a.md", "/b.md":
			fmt.Fprintf(w, "# Page %s\n\nBadgers dig setts.\n", r.URL.Path[1:2])
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	db := filled(t)
	do(t, onFile, db, "indexer", "user-agent", "mybot/9")
	do(t, onFile, db, "indexer", "robots", "on")
	r := do(t, onFile, db, "indexer", "build", srv.URL)
	if !strings.Contains(r.out, "added 1") {
		t.Fatalf("robots on should skip /a.md: %+v", r)
	}
	if !agents["mybot/9"] {
		t.Errorf("the stored user-agent was not sent: %v", agents)
	}
	do(t, onFile, db, "indexer", "robots", "off")
	r = do(t, onFile, db, "indexer", "build", srv.URL)
	if !strings.Contains(r.out, "added 1") || !strings.Contains(r.out, "unchanged 1") {
		t.Errorf("robots off should read /a.md as well: %+v", r)
	}
}
