package remote_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
)

// PL-0002 phase 2d (DR-0021 item 16): Survey says what a site offers so the
// right build strategy can be chosen: the /.well-known/ files, a published
// index, sitemaps, an OpenSearch description, feeds, and a guess at how many
// documents there are, with the source of the guess. The server is real.

type fake struct {
	*httptest.Server
	mu     sync.Mutex
	files  map[string]string // path to body
	link   string            // a Link header on every response
	status map[string]int    // paths that answer a status
	asked  []string
}

func newFake(t *testing.T, files map[string]string) *fake {
	t.Helper()
	f := &fake{files: files}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		body, ok := f.files[r.URL.Path]
		link := f.link
		f.asked = append(f.asked, r.URL.Path)
		status := f.status[r.URL.Path]
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		if link != "" {
			w.Header().Set("Link", link)
		}
		fmt.Fprint(w, strings.ReplaceAll(body, "{host}", r.Host))
	}))
	t.Cleanup(f.Close)
	return f
}

func survey(t *testing.T, f *fake) *remote.Survey {
	t.Helper()
	s, err := remote.Inspect(context.Background(), fetch.Options{}, f.URL+"/")
	if err != nil {
		t.Fatalf("survey: %v", err)
	}
	return s
}

func urlset(n int) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "<url><loc>https://example.org/p%d.md</loc></url>", i)
	}
	return b.String() + "</urlset>"
}

const opml3 = `<?xml version="1.0"?><opml version="2.0"><head/><body><outline text="a" url="https://example.org/a.md"/><outline text="b" url="https://example.org/b.md"/><outline text="c" url="https://example.org/c.md"/></body></opml>`

const rss2 = `<?xml version="1.0"?><rss version="2.0"><channel><title>x</title><item><title>a</title></item><item><title>b</title></item></channel></rss>`

func TestSurveyReportsEveryKindOfSourceAndPrefersTheOutlineForTheCount(t *testing.T) {
	f := newFake(t, map[string]string{
		"/":                        `<html><head><link rel="search" type="application/opensearchdescription+xml" href="/os.xml"><link rel="alternate" type="application/rss+xml" href="/feed.xml"></head></html>`,
		"/.well-known/toc.opml":    opml3,
		"/robots.txt":              "User-agent: *\nSitemap: http://{host}/sitemap.xml\n",
		"/sitemap.xml":             urlset(5),
		"/os.xml":                  `<OpenSearchDescription xmlns="http://a9.com/-/spec/opensearch/1.1/"/>`,
		"/feed.xml":                rss2,
		"/.well-known/bonbon.json": `{}`,
	})
	s := survey(t, f)
	found := map[string]bool{}
	for _, w := range s.WellKnown {
		found[w.Name] = w.Found
	}
	if !found["toc.opml"] || !found["bonbon.json"] || found["cmarkfind.json"] {
		t.Errorf("well-known %+v", s.WellKnown)
	}
	if len(s.Sitemaps) != 1 || s.Sitemaps[0].Count != 5 {
		t.Errorf("sitemaps %+v", s.Sitemaps)
	}
	if s.OpenSearch != f.URL+"/os.xml" {
		t.Errorf("opensearch %q", s.OpenSearch)
	}
	if len(s.Feeds) != 1 || s.Feeds[0].Count != 2 || s.Feeds[0].Address != f.URL+"/feed.xml" {
		t.Errorf("feeds %+v", s.Feeds)
	}
	if d := s.Documents; d.Count != 3 || d.Source != "toc.opml" || d.AtLeast {
		t.Errorf("documents %+v", d)
	}
	if s.Index != nil {
		t.Errorf("an index was invented: %+v", s.Index)
	}
}

func TestSurveyCountsASitemapWhenThereIsNoOutlineAndAFeedIsALowerBound(t *testing.T) {
	f := newFake(t, map[string]string{"/sitemap.xml": urlset(7), "/feed.xml": rss2})
	s := survey(t, f)
	if d := s.Documents; d.Count != 7 || d.Source != "sitemap" || d.AtLeast {
		t.Errorf("sitemap: %+v", d)
	}
	g := newFake(t, map[string]string{"/feed.xml": rss2})
	s = survey(t, g)
	if d := s.Documents; d.Count != 2 || d.Source != "feed" || !d.AtLeast {
		t.Errorf("feed: %+v", d)
	}
}

func TestSurveySumsTheSitemapsOfASitemapIndex(t *testing.T) {
	f := newFake(t, map[string]string{
		"/sitemap.xml": `<?xml version="1.0"?><sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"><sitemap><loc>http://{host}/s1.xml</loc></sitemap><sitemap><loc>http://{host}/s2.xml</loc></sitemap></sitemapindex>`,
		"/s1.xml":      urlset(3),
		"/s2.xml":      urlset(4),
	})
	s := survey(t, f)
	if d := s.Documents; d.Count != 7 || d.Source != "sitemap" {
		t.Errorf("documents %+v (sitemaps %+v)", d, s.Sitemaps)
	}
}

func TestSurveyReadsTheOpenSearchDescriptionFromALinkHeader(t *testing.T) {
	f := newFake(t, map[string]string{"/": "hello", "/search/os.xml": `<OpenSearchDescription/>`})
	f.link = `</search/os.xml>; rel="search"; type="application/opensearchdescription+xml"`
	if s := survey(t, f); s.OpenSearch != f.URL+"/search/os.xml" {
		t.Errorf("opensearch %q", s.OpenSearch)
	}
}

func TestSurveyOfANothingSiteSaysSoAndFindsNoIndex(t *testing.T) {
	f := newFake(t, map[string]string{"/": "<html></html>"})
	s := survey(t, f)
	if !s.Nothing() || s.Documents.Count != 0 || s.Index != nil {
		t.Errorf("%+v", s)
	}
}

func TestSurveyKeepsTheIndexAnswerOfDiscover(t *testing.T) {
	s := serve(t, buildIndex(t, 3))
	r, err := remote.Inspect(context.Background(), fetch.Options{}, s.URL+"/")
	if err != nil || r.Index == nil || r.Index.Generation != 3 || r.Index.Pages != 3 {
		t.Fatalf("%+v %v", r, err)
	}
	if r.Nothing() {
		t.Error("a site with an index is not nothing")
	}
}

func TestSurveyOfAFileNamingAMissingManifestStillSaysWhy(t *testing.T) {
	f := newFake(t, map[string]string{"/.well-known/cmarkfind.json": `{"index": "/elsewhere/manifest.json"}`})
	s := survey(t, f)
	if s.Index != nil || !strings.Contains(s.IndexNote, "/elsewhere/manifest.json") || !s.Nothing() {
		t.Errorf("%+v", s)
	}
}

func TestSurveyDoesNotFollowAFeedToAnotherOrigin(t *testing.T) {
	other := newFake(t, map[string]string{"/feed.xml": rss2})
	f := newFake(t, map[string]string{"/": `<link rel="alternate" type="application/rss+xml" href="` + other.URL + `/feed.xml">`})
	s := survey(t, f)
	if len(s.Feeds) != 0 || len(other.asked) != 0 {
		t.Errorf("feeds %+v, other origin asked %v", s.Feeds, other.asked)
	}
}

func TestSurveyOfAnUnreachableSiteIsAnError(t *testing.T) {
	f := newFake(t, nil)
	url := f.URL
	f.Close()
	if _, err := remote.Inspect(context.Background(), fetch.Options{}, url+"/"); err == nil {
		t.Error("no error for a site that cannot be reached")
	}
}
