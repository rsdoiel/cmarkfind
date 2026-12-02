package remote_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
)

// PL-0006 slice 1: sitemaps are found at the host root too, gzipped ones are
// read, a subfolder site counts only its own addresses, and a sitemap that is
// there but cannot be read is said, not left out.

func gz(t *testing.T, s string) string {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// locs is a urlset of n addresses under base.
func locs(base string, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "<url><loc>%sp%d.md</loc></url>", base, i)
	}
	return `<?xml version="1.0"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + b.String() + "</urlset>"
}

func sitemapIndex(addrs ...string) string {
	var b strings.Builder
	for _, a := range addrs {
		b.WriteString("<sitemap><loc>" + a + "</loc></sitemap>")
	}
	return `<?xml version="1.0"?><sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + b.String() + "</sitemapindex>"
}

func surveyAt(t *testing.T, addr string) *remote.Survey {
	t.Helper()
	s, err := remote.Inspect(context.Background(), fetch.Options{}, addr)
	if err != nil {
		t.Fatalf("survey: %v", err)
	}
	return s
}

func (f *fake) set(path, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[path] = body
}

func (f *fake) times(path string) (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.asked {
		if p == path {
			n++
		}
	}
	return n
}

func TestSurveyOfASubfolderReadsRobotsAndItsSitemapAtTheHostRoot(t *testing.T) {
	f := newFake(t, map[string]string{"/robots.txt": "Sitemap: http://{host}/maps/all.xml\n"})
	f.set("/maps/all.xml", locs(f.URL+"/blog/", 3))
	s := surveyAt(t, f.URL+"/blog/")
	if len(s.Sitemaps) != 1 || s.Sitemaps[0].Address != f.URL+"/maps/all.xml" || s.Sitemaps[0].Count != 3 {
		t.Fatalf("sitemaps %+v", s.Sitemaps)
	}
	if f.times("/blog/robots.txt") != 0 {
		t.Error("robots.txt was asked for in the folder")
	}
}

func TestSurveyOfASubfolderFindsSitemapXMLAtTheHostRootAndCountsOnlyItsOwn(t *testing.T) {
	f := newFake(t, map[string]string{})
	all := strings.Replace(locs(f.URL+"/blog/", 3), "</urlset>", "<url><loc>"+f.URL+"/other.md</loc></url><url><loc>"+f.URL+"/blogger/x.md</loc></url></urlset>", 1)
	f.set("/sitemap.xml", all)
	s := surveyAt(t, f.URL+"/blog/")
	if len(s.Sitemaps) != 1 || s.Sitemaps[0].Count != 3 || s.Sitemaps[0].Outside != 2 {
		t.Fatalf("sitemaps %+v", s.Sitemaps)
	}
	if d := s.Documents; d.Count != 3 || d.Source != "sitemap" {
		t.Errorf("documents %+v", d)
	}
}

func TestSurveyPrefersTheSubfoldersOwnSitemap(t *testing.T) {
	f := newFake(t, map[string]string{})
	f.set("/blog/sitemap.xml", locs(f.URL+"/blog/", 2))
	f.set("/sitemap.xml", locs(f.URL+"/", 9))
	s := surveyAt(t, f.URL+"/blog/")
	if len(s.Sitemaps) != 1 || s.Sitemaps[0].Count != 2 || f.times("/sitemap.xml") != 0 {
		t.Errorf("sitemaps %+v", s.Sitemaps)
	}
}

func TestSurveyOfASubfolderWithNoneOfItsAddressesTakesTheCountFromAFeed(t *testing.T) {
	f := newFake(t, map[string]string{"/blog/feed.xml": rss2})
	f.set("/sitemap.xml", locs(f.URL+"/", 4))
	s := surveyAt(t, f.URL+"/blog/")
	if len(s.Sitemaps) != 1 || s.Sitemaps[0].Count != 0 || s.Sitemaps[0].Outside != 4 {
		t.Errorf("sitemaps %+v", s.Sitemaps)
	}
	if s.Documents.Source != "feed" {
		t.Errorf("documents %+v", s.Documents)
	}
}

func TestSurveyReadsAGzippedSitemap(t *testing.T) {
	f := newFake(t, map[string]string{})
	f.set("/sitemap.xml.gz", gz(t, urlset(6)))
	s := survey(t, f)
	if len(s.Sitemaps) != 1 || s.Sitemaps[0].Count != 6 || s.Sitemaps[0].Problem != "" {
		t.Errorf("sitemaps %+v", s.Sitemaps)
	}
}

func TestSurveyReadsAGzippedSitemapNamedByRobotsAndGzippedChildren(t *testing.T) {
	f := newFake(t, map[string]string{"/robots.txt": "Sitemap: http://{host}/index.xml.gz\n"})
	f.set("/index.xml.gz", gz(t, sitemapIndex(f.URL+"/s1.xml.gz", f.URL+"/s2.xml.gz")))
	f.set("/s1.xml.gz", gz(t, urlset(3)))
	f.set("/s2.xml.gz", gz(t, urlset(4)))
	s := survey(t, f)
	if d := s.Documents; d.Count != 7 || d.Source != "sitemap" || d.AtLeast {
		t.Errorf("documents %+v (sitemaps %+v)", d, s.Sitemaps)
	}
}

// problemOf is the one listing for path, which must carry a problem naming want.
func problemOf(t *testing.T, s *remote.Survey, address, want string) {
	t.Helper()
	for _, l := range s.Sitemaps {
		if l.Address == address {
			if !strings.Contains(l.Problem, want) {
				t.Errorf("%s: problem %q, want %q", address, l.Problem, want)
			}
			return
		}
	}
	t.Errorf("%s is not listed: %+v", address, s.Sitemaps)
}

const overSitemap = 50<<20 + 1

func TestSurveySaysASitemapIsTooLargeAndSoTheCountIsALowerBound(t *testing.T) {
	f := newFake(t, map[string]string{})
	f.set("/sitemap.xml", "<urlset>"+strings.Repeat(" ", overSitemap)+"</urlset>")
	s := survey(t, f)
	problemOf(t, s, f.URL+"/sitemap.xml", "over 50 MiB")
	if s.Nothing() {
		t.Error("a sitemap that cannot be read is still reported")
	}
}

func TestSurveyStopsAGzipThatExpandsPastTheLimit(t *testing.T) {
	f := newFake(t, map[string]string{})
	f.set("/sitemap.xml.gz", gz(t, "<urlset>"+strings.Repeat(" ", overSitemap)+"</urlset>"))
	problemOf(t, survey(t, f), f.URL+"/sitemap.xml.gz", "over 50 MiB")
}

func TestSurveySaysABrokenSitemapCannotBeRead(t *testing.T) {
	f := newFake(t, map[string]string{})
	f.set("/sitemap.xml.gz", "\x1f\x8bnot really")
	problemOf(t, survey(t, f), f.URL+"/sitemap.xml.gz", "gzip")
	g := newFake(t, map[string]string{"/sitemap.xml": "<urlset><url><loc>x</loc></url><url>"})
	problemOf(t, survey(t, g), g.URL+"/sitemap.xml", "well formed")
}

func TestSurveySaysWhatIsWrongWithASitemapRobotsNames(t *testing.T) {
	f := newFake(t, map[string]string{"/robots.txt": "Sitemap: http://{host}/gone.xml\nSitemap: http://{host}/page.html\n", "/page.html": "<html></html>"})
	s := survey(t, f)
	problemOf(t, s, f.URL+"/gone.xml", "HTTP 404")
	problemOf(t, s, f.URL+"/page.html", "not a sitemap")
}

func TestSurveyDoesNotTakeASoft404ForASitemap(t *testing.T) {
	f := newFake(t, map[string]string{"/sitemap.xml": "<html><body>no such page</body></html>"})
	if s := survey(t, f); len(s.Sitemaps) != 0 {
		t.Errorf("sitemaps %+v", s.Sitemaps)
	}
}

func TestSurveySaysAChildSitemapThatIsMissing(t *testing.T) {
	f := newFake(t, map[string]string{})
	f.set("/sitemap.xml", sitemapIndex(f.URL+"/s1.xml", f.URL+"/s2.xml"))
	f.set("/s1.xml", urlset(3))
	s := survey(t, f)
	problemOf(t, s, f.URL+"/s2.xml", "HTTP 404")
	if d := s.Documents; d.Count != 3 || !d.AtLeast {
		t.Errorf("documents %+v", d)
	}
}
