package cli

import (
	"strings"
	"testing"
)

// PL-0002 phase 2d: discover reports what a site offers (DR-0021 item 16).

const discOPML = `<?xml version="1.0"?><opml version="2.0"><head/><body><outline text="a" url="https://example.org/a.md"/><outline text="b" url="https://example.org/b.md"/></body></opml>`

func discSite(t *testing.T, dir string) *site {
	s := publish(t, dir)
	s.put("/", `<html><head><link rel="search" type="application/opensearchdescription+xml" href="/os.xml"><link rel="alternate" type="application/rss+xml" href="/feed.xml"></head></html>`)
	s.put("/.well-known/toc.opml", discOPML)
	s.put("/sitemap.xml", `<urlset><url><loc>https://example.org/a.md</loc></url><url><loc>https://example.org/b.md</loc></url><url><loc>https://example.org/c.md</loc></url></urlset>`)
	s.put("/os.xml", `<OpenSearchDescription/>`)
	s.put("/feed.xml", `<rss version="2.0"><channel><item/><item/><item/><item/></channel></rss>`)
	return s
}

func TestDiscoverReportsWhatASiteOffersAndHowManyDocuments(t *testing.T) {
	s := discSite(t, "")
	r := do(t, onFile, newDB(t), "discover", s.root())
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{
		"well-known toc.opml found",
		"well-known cmarkfind.json not found",
		"well-known bonbon.json not found",
		"index none",
		"sitemap " + s.URL + "/sitemap.xml, 3 documents",
		"opensearch " + s.URL + "/os.xml",
		"feed " + s.URL + "/feed.xml, at least 4 documents",
		"documents 2 from toc.opml",
	} {
		if !strings.Contains(r.out, want+"\n") {
			t.Errorf("no line %q in\n%s", want, r.out)
		}
	}
}

func TestDiscoverJSONHasTheSameFacts(t *testing.T) {
	s := discSite(t, buildPublished(t, 7))
	r := do(t, onFile, newDB(t), "discover", "-json", s.root())
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	j := parseJSON(t, r.out)
	if j["generation"] != float64(7) || j["pages"] != float64(3) || j["manifest"] != s.URL+"/cmarkfind/manifest.json" {
		t.Errorf("the index keys changed: %s", r.out)
	}
	d, _ := j["documents"].(map[string]any)
	if d["count"] != float64(2) || d["source"] != "toc.opml" || d["at_least"] != false {
		t.Errorf("documents %v", j["documents"])
	}
	if len(j["sitemaps"].([]any)) != 1 || len(j["feeds"].([]any)) != 1 || j["opensearch"] != s.URL+"/os.xml" {
		t.Errorf("%s", r.out)
	}
	wk, _ := j["well_known"].([]any)
	if len(wk) != 3 {
		t.Errorf("well_known %v", wk)
	}
}

func TestDiscoverOfASiteWithOnlyAnOutlineSucceedsWithNoIndex(t *testing.T) {
	s := publish(t, "")
	s.put("/.well-known/toc.opml", discOPML)
	r := do(t, onFile, newDB(t), "discover", s.root())
	if r.code != 0 || !strings.Contains(r.out, "index none") || !strings.Contains(r.out, "documents 2 from toc.opml") {
		t.Errorf("%+v", r)
	}
}

func TestDiscoverOfASiteWithNothingIsStillExitOneWithTheOldWords(t *testing.T) {
	s := publish(t, "")
	r := do(t, onFile, newDB(t), "discover", s.root())
	if r.code != 1 || !strings.Contains(r.errOut, "no index is published") {
		t.Errorf("%+v", r)
	}
}

func TestDiscoverOfAManifestAddressReportsOnlyTheIndex(t *testing.T) {
	s := discSite(t, buildPublished(t, 2))
	r := do(t, onFile, newDB(t), "discover", s.URL+"/cmarkfind/manifest.json")
	if r.code != 0 || !strings.Contains(r.out, "generation 2\n") || strings.Contains(r.out, "well-known") || strings.Contains(r.out, "sitemap") {
		t.Errorf("%+v", r)
	}
}
