package cli

import (
	"strings"
	"testing"
)

// PL-0006 slice 1: discover says what lies outside a subfolder site and which
// sitemap it could not read.

func TestDiscoverReportsSitemapProblemsAndAddressesOutsideTheFolder(t *testing.T) {
	s := publish(t, "")
	s.put("/robots.txt", "Sitemap: "+s.URL+"/sitemap.xml\nSitemap: "+s.URL+"/gone.xml\n")
	s.put("/sitemap.xml", "<urlset><url><loc>"+s.URL+"/blog/a.md</loc></url><url><loc>"+s.URL+"/b.md</loc></url></urlset>")
	r := do(t, onFile, newDB(t), "discover", s.URL+"/blog/")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{
		"sitemap " + s.URL + "/sitemap.xml, 1 document, 1 outside this folder",
		"sitemap " + s.URL + "/gone.xml, cannot be read: HTTP 404",
		"documents at least 1 from sitemap",
	} {
		if !strings.Contains(r.out, want+"\n") {
			t.Errorf("no line %q in\n%s", want, r.out)
		}
	}
	r = do(t, onFile, newDB(t), "discover", "-json", s.URL+"/blog/")
	maps, _ := parseJSON(t, r.out)["sitemaps"].([]any)
	if len(maps) != 2 {
		t.Fatalf("%s", r.out)
	}
	if m := maps[0].(map[string]any); m["outside"] != float64(1) {
		t.Errorf("%v", m)
	}
	if m := maps[1].(map[string]any); m["problem"] != "HTTP 404" {
		t.Errorf("%v", m)
	}
}
