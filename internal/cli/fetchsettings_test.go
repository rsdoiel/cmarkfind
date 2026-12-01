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
// file, set with server set and listed by server show; indexer build has no
// option for them.

func TestRobotsAndUserAgentAreSettingsWithDefaults(t *testing.T) {
	db := filled(t)
	show := do(t, "-db", db, "server", "show").out
	for _, want := range []string{"robots on (default)", "user-agent cmarkfind/"} {
		if !strings.Contains(show, want) {
			t.Errorf("show lacks %q:\n%s", want, show)
		}
	}
	if r := do(t, "-db", db, "server", "set", "robots", "off"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := do(t, "-db", db, "server", "set", "user-agent", "mybot/1.0"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	show = do(t, "-db", db, "server", "show").out
	for _, want := range []string{"robots off (stored)", "user-agent mybot/1.0 (stored)"} {
		if !strings.Contains(show, want) {
			t.Errorf("after set, show lacks %q:\n%s", want, show)
		}
	}
	m := parseJSON(t, do(t, "-db", db, "server", "show", "-json").out)["settings"].(map[string]any)
	if s := m["robots"].(map[string]any); s["value"] != false || s["stored"] != true {
		t.Errorf("robots json %v", s)
	}
	do(t, "-db", db, "server", "set", "robots", "default")
	do(t, "-db", db, "server", "set", "user-agent", "default")
	if show = do(t, "-db", db, "server", "show").out; !strings.Contains(show, "robots on (default)") {
		t.Errorf("after default:\n%s", show)
	}
}

func TestBadRobotsAndUserAgentValuesAreUsageErrors(t *testing.T) {
	db := filled(t)
	for _, c := range [][]string{
		{"robots", "maybe"},
		{"user-agent", ""},
		{"user-agent", "two\nlines"},
		{"user-agent", strings.Repeat("x", 300)},
	} {
		if r := do(t, append([]string{"-db", db, "server", "set"}, c...)...); r.code != 2 {
			t.Errorf("%q: %+v", c, r)
		}
	}
}

func TestIndexerBuildHasNoRobotsUserAgentSiteURLOrDepthOption(t *testing.T) {
	for _, flag := range [][]string{{"-robots=false"}, {"-user-agent", "x"}, {"-site-url", "https://example.org"}, {"-depth", "2"}} {
		args := append(append([]string{"-db", dbPath(t), "indexer", "build"}, flag...), localSite(t))
		if r := do(t, args...); r.code != 2 {
			t.Errorf("%v: %+v, want exit 2", flag, r)
		}
	}
	if r := do(t, "-db", dbPath(t), "indexer", "build", localSite(t), "https://example.org", "extra"); r.code != 2 {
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
	do(t, "-db", db, "server", "set", "user-agent", "mybot/9")
	do(t, "-db", db, "server", "set", "robots", "on")
	r := do(t, "-db", db, "indexer", "build", "-pause", "0s", srv.URL)
	if !strings.Contains(r.out, "added 1") {
		t.Fatalf("robots on should skip /a.md: %+v", r)
	}
	if !agents["mybot/9"] {
		t.Errorf("the stored user-agent was not sent: %v", agents)
	}
	do(t, "-db", db, "server", "set", "robots", "off")
	r = do(t, "-db", db, "indexer", "build", "-pause", "0s", srv.URL)
	if !strings.Contains(r.out, "added 1") || !strings.Contains(r.out, "unchanged 1") {
		t.Errorf("robots off should read /a.md as well: %+v", r)
	}
}
