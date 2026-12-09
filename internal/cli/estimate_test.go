package cli

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

// PL-0006 slice 10 (#11): discover says what a build and a download take. The
// request time is measured on a real clock here, so the tests read around it;
// remote has the arithmetic with a fake one.

func matching(t *testing.T, out, pattern string) {
	t.Helper()
	if !regexp.MustCompile("(?m)^" + pattern + "$").MatchString(out) {
		t.Errorf("no line matching %q in\n%s", pattern, out)
	}
}

const each = ` \(a 1s wait and \d+(\.\d+)?m?s for each request, at the default -pause\)`

func TestDiscoverEstimatesABuildAndTheBuildMakesThoseRequests(t *testing.T) {
	s := publish(t, "")
	s.put("/.well-known/toc.opml", `<opml version="2.0"><head/><body><outline text="a" url="`+s.URL+`/a.md"/><outline text="b" url="`+s.URL+`/b.md"/></body></opml>`)
	s.put("/a.md", "# A\n\notter\n")
	s.put("/b.md", "# B\n\nbadger\n")
	db := newDB(t)
	r := do(t, onFile, db, "discover", s.root())
	// 4 requests of a little over 1s each, in whole seconds, rounded up
	matching(t, r.out, `build 4 requests for 2 pages, about 5s`+each)
	absentLines(t, r.out, "download", "cannot build", "as ")
	j := parseJSON(t, do(t, onFile, db, "discover", "-json", s.root()).out)
	m, _ := j["build_estimate"].(map[string]any)
	if m["requests"] != 4.0 || m["pages"] != 2.0 || m["pause_seconds"] != 1.0 || m["at_least"] != false {
		t.Fatalf("%v", j)
	}
	if sec, per := m["seconds"].(float64), m["request_seconds"].(float64); sec < 4 || sec > 4*(1+per)+0.001 {
		t.Errorf("%v seconds at %v a request", sec, per)
	}
	before := len(s.asked())
	if b := do(t, onFile, db, "indexer", "build", s.root()); b.code != 0 {
		t.Fatalf("%+v", b)
	}
	if got := len(s.asked()) - before; got != 4 {
		t.Errorf("the build made %d requests: %q", got, s.asked()[before:])
	}
}

func TestDiscoverSaysAnEstimateIsALowerBound(t *testing.T) {
	s := publish(t, "")
	s.put("/.well-known/toc.opml", `<opml version="2.0"><head/><body><outline text="a" url="`+s.URL+`/a.md"/><outline text="m" type="include" url="`+s.URL+`/m.opml"/></body></opml>`)
	r := do(t, onFile, newDB(t), "discover", s.root())
	matching(t, r.out, `build at least 4 requests for at least 1 page, at least 5s`+each)
}

func TestDiscoverSaysWhatAPublishedIndexTakesToDownload(t *testing.T) {
	s := publish(t, buildPublished(t, 3))
	r := do(t, onFile, newDB(t), "discover", s.root())
	matching(t, r.out, `download \d+ requests for \d+ pages, at least \d+ bytes, about [0-9hms]+ \(a 1s wait and \d+(\.\d+)?m?s for each request\) with indexer download`)
	lines(t, r.out, "cannot build: indexer build cannot build this site today: no toc.opml")
	j := parseJSON(t, do(t, onFile, newDB(t), "discover", "-json", s.root()).out)
	m, _ := j["download_estimate"].(map[string]any)
	if m["requests"] == nil || m["bytes"] == nil || j["no_build"] != "no toc.opml" || j["build_estimate"] != nil {
		t.Errorf("%v", j)
	}
}

func TestDiscoverGivesASitemapsFigureOnlyAsWhatThosePagesWouldTake(t *testing.T) {
	s := publish(t, "")
	s.put("/sitemap.xml", `<urlset><url><loc>`+s.URL+`/a.md</loc></url><url><loc>`+s.URL+`/b.md</loc></url></urlset>`)
	r := do(t, onFile, newDB(t), "discover", s.root())
	lines(t, r.out, "cannot build: indexer build cannot build this site today: no toc.opml")
	matching(t, r.out, `as many pages as the sitemap lists \(2\) would take about 3s`+each)
	absentLines(t, r.out, "build ", "download")
	j := parseJSON(t, do(t, onFile, newDB(t), "discover", "-json", s.root()).out)
	if m, _ := j["pages_estimate"].(map[string]any); m["pages"] != 2.0 {
		t.Errorf("%v", j)
	}
}

func TestDiscoverGivesNoBuildEstimateWhenABuildIsRefusedOrItStops(t *testing.T) {
	s := publish(t, "")
	s.put("/robots.txt", "User-agent: *\nDisallow: /.well-known/\n")
	s.put("/.well-known/toc.opml", oneOutline)
	r := do(t, onFile, newDB(t), "discover", s.root())
	absentLines(t, r.out, "build 1", "build at", "cannot build", "as many")
	stop := limited(t, "/opensearch.xml", http.StatusTooManyRequests, nil)
	r = do(t, onFile, newDB(t), "discover", stop.root())
	if r.code != 69 || strings.Contains(r.out, "\nbuild ") || strings.Contains(r.out, "cannot build") {
		t.Errorf("%+v", r)
	}
}

func TestAnEstimateIsInWholeSecondsRoundedUp(t *testing.T) {
	for d, want := range map[time.Duration]string{0: "0s", time.Millisecond: "1s", 20800 * time.Millisecond: "21s", time.Hour + time.Millisecond: "1h0m1s"} {
		if got := wholeSeconds(d); got != want {
			t.Errorf("%s: %s, want %s", d, got, want)
		}
	}
}
