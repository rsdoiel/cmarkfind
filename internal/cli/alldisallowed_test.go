package cli

import (
	"strings"
	"testing"
)

// PL-0006 slice 8: a site whose robots.txt allows none of the pages its
// toc.opml lists is reported, and a build of it is not a success.

const (
	privateOutline = `<opml version="2.0"><head/><body><outline text="a" url="/private/a.md"/><outline text="b" url="/private/b.md"/></body></opml>`
	noPrivate      = "User-agent: *\nDisallow: /private/\n"
)

func privateSite(t *testing.T, robots string) *site {
	s := publish(t, "")
	s.put("/.well-known/toc.opml", privateOutline)
	s.put("/private/a.md", "# Apple\n")
	s.put("/private/b.md", "# Banana\n")
	if robots != "" {
		s.put("/robots.txt", robots)
	}
	return s
}

func TestDiscoverSaysABuildIsRefusedWhenEveryEntryIsDisallowed(t *testing.T) {
	s := privateSite(t, noPrivate)
	db := newDB(t)
	r := do(t, onFile, db, "discover", s.root())
	if r.code != 1 {
		t.Errorf("%+v", r)
	}
	want := "robots.txt disallows all 2 toc.opml entries"
	lines(t, r.out, "toc.opml entries disallowed 2 of 2", "build refused: "+want)
	j := parseJSON(t, do(t, onFile, db, "discover", "-json", s.root()).out)
	rb, _ := j["robots"].(map[string]any)
	if rb["build_refused"] != want || j["blocked"] != true {
		t.Errorf("robots %v blocked %v", rb, j["blocked"])
	}
}

func TestDiscoverWithAPublishedIndexRefusesTheBuildButExitsZero(t *testing.T) {
	s := publish(t, buildPublished(t, 1))
	s.put("/.well-known/toc.opml", privateOutline)
	s.put("/robots.txt", noPrivate)
	r := do(t, onFile, newDB(t), "discover", s.root())
	if r.code != 0 {
		t.Errorf("%+v", r)
	}
	lines(t, r.out, "build refused: robots.txt disallows all 2 toc.opml entries")
}

// An include may list pages that are allowed, and discover does not follow it.
func TestDiscoverDoesNotRefuseWhenTheOutlineIncludesAnother(t *testing.T) {
	s := privateSite(t, noPrivate)
	s.put("/.well-known/toc.opml", `<opml version="2.0"><head/><body><outline text="a" url="/private/a.md"/><outline text="more" type="include" url="/more.opml"/></body></opml>`)
	r := do(t, onFile, newDB(t), "discover", s.root())
	if r.code != 0 {
		t.Errorf("%+v", r)
	}
	absentLines(t, r.out, "build refused")
}

func TestAFirstBuildOfAFullyDisallowedSiteExitsOneAndMakesNoSet(t *testing.T) {
	s := privateSite(t, noPrivate)
	db := newDB(t)
	r := do(t, onFile, db, "indexer", "build", s.root())
	if r.code != 1 || !strings.Contains(r.errOut, "robots.txt allows none of the 2 pages") || strings.Contains(r.errOut, "removed") {
		t.Errorf("%+v", r)
	}
	if !strings.Contains(r.out, "forbidden 2") {
		t.Errorf("no report: %+v", r)
	}
	if got := sourceOf(t, db, s.setName()); got != "" {
		t.Errorf("a set was made: %q", got)
	}
}

func TestARebuildOfAFullyDisallowedSiteRemovesTheSetAndSaysSo(t *testing.T) {
	for _, verb := range []string{"build", "replace"} {
		t.Run(verb, func(t *testing.T) {
			s := privateSite(t, "")
			db := newDB(t)
			if r := do(t, onFile, db, "indexer", "build", s.root()); r.code != 0 {
				t.Fatalf("%+v", r)
			}
			s.put("/robots.txt", noPrivate)
			arg := s.root()
			if verb == "replace" {
				arg = s.setName()
			}
			r := do(t, onFile, db, "indexer", verb, arg)
			if r.code != 1 || !strings.Contains(r.errOut, "robots.txt allows none of the 2 pages") || !strings.Contains(r.errOut, "the index set was removed") {
				t.Errorf("%+v", r)
			}
			if got := sourceOf(t, db, s.setName()); got != "" {
				t.Errorf("the set is still there: %q", got)
			}
		})
	}
}

func TestABuildWithOneAllowedPageStillSucceeds(t *testing.T) {
	s := privateSite(t, "User-agent: *\nDisallow: /private/b.md\n")
	r := do(t, onFile, newDB(t), "indexer", "build", s.root())
	if r.code != 0 {
		t.Errorf("%+v", r)
	}
}

// A page with entries under it is built too, though discover's count is of the leaves.
func TestDiscoverDoesNotRefuseWhenAPageWithEntriesUnderItIsAllowed(t *testing.T) {
	s := privateSite(t, noPrivate)
	s.put("/.well-known/toc.opml", `<opml version="2.0"><head/><body><outline text="month" url="/month.md"><outline text="a" url="/private/a.md"/></outline></body></opml>`)
	r := do(t, onFile, newDB(t), "discover", s.root())
	if r.code != 0 {
		t.Errorf("%+v", r)
	}
	absentLines(t, r.out, "build refused")
}
