package server_test

import (
	"strings"
	"testing"
)

// The tests of cmarkfind PL-0001, phase 1: what a person reads on the server's
// pages says index set. The paths, the `set` parameter and the JSON keys are
// read by programs and stay (phase 2).

func TestTheServerPagesSayIndexSet(t *testing.T) {
	db, _ := mainCorpus(t)
	e := start(t, db, defaults())
	cases := []struct{ path, has string }{
		{"/", "Search the index sets of this cmarkfind"},
		{"/", "The index sets that can be searched"},
		{"/opensearch.xml", "Search the index sets of this cmarkfind"},
		{"/sets", "# Index sets"},
		{"/sets.html", "<title>Index sets"},
		{"/stats", "built index sets"},
		{"/stats", "downloaded index sets"},
		{"/stats", "referenced index sets"},
		{"/stats.html", "referenced index sets"},
	}
	for _, c := range cases {
		if b := must(t, e.get(c.path), 200).body; !strings.Contains(b, c.has) {
			t.Errorf("%s lacks %q:\n%s", c.path, c.has, b)
		}
	}
	if b := must(t, e.get("/index.html"), 200).body; !strings.Contains(b, ">index sets</a>") {
		t.Errorf("the navigation link says sets:\n%s", b)
	}
}

func TestTheServerKeepsWhatProgramsRead(t *testing.T) {
	db, _ := mainCorpus(t)
	e := start(t, db, defaults())
	if j := jsonOf(t, must(t, e.get("/sets.json"), 200)); j["sets"] == nil {
		t.Errorf(`/sets.json lost its "sets" key: %v`, j)
	}
	c := jsonOf(t, must(t, e.get("/stats.json"), 200))["corpus"].(map[string]any)
	for _, k := range []string{"sets", "local", "mirror", "reference"} {
		if _, ok := c[k]; !ok {
			t.Errorf(`/stats.json corpus lost "%s": %v`, k, c)
		}
	}
}

func TestTheServerErrorsSayIndexSet(t *testing.T) {
	db, _ := mainCorpus(t)
	e := start(t, db, defaults())
	r := e.get("/search.json?q=tomatoes&set=nosuch")
	if r.status != 400 || !strings.Contains(r.body, "no index set has that name") {
		t.Errorf("%d %s", r.status, r.body)
	}
}
