package remote

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"

	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/toc"
)

// wellKnownFiles are the files under /.well-known/ that Inspect looks for. A
// folder cannot be listed over HTTP, so a file that is not named here is not found.
var wellKnownFiles = []string{"toc.opml", "cmarkfind.json", "bonbon.json"}

const (
	maxSmall    = 1 << 20  // a feed, a description, robots.txt, the home page
	maxSitemap  = 50 << 20 // a sitemap, as sent and as decompressed: the protocol's limit
	maxChildren = 10       // the sitemaps of a sitemap index that are read
)

/** WellKnownFile is one file under /.well-known/ that Inspect looked for.
 *
 * Fields:
 *   Name (string)    — the file name, such as toc.opml
 *   Address (string) — where it was looked for
 *   Found (bool)     — whether the site served it
 */
type WellKnownFile struct {
	Name    string
	Address string
	Found   bool
}

/** Listing is a sitemap or a feed and how many documents it lists.
 *
 * Fields:
 *   Address (string) — where it is
 *   Count (int)      — the documents it lists
 *   AtLeast (bool)   — the count is a lower bound: a feed lists recent items only, and a
 *                      sitemap index may name sitemaps that are not read
 *   Outside (int)    — the addresses a sitemap lists outside the site's folder; not in Count
 *   Problem (string) — why a sitemap that is there or is named cannot be read, "" when it was
 */
type Listing struct {
	Address string
	Count   int
	AtLeast bool
	Outside int
	Problem string
}

/** Estimate is a guess at how many documents a site has and where the guess comes from.
 *
 * Fields:
 *   Count (int)     — the documents; 0 when no source says
 *   Source (string) — "toc.opml", "sitemap" or "feed"; "" when no source says
 *   AtLeast (bool)  — the count is a lower bound
 */
type Estimate struct {
	Count   int
	Source  string
	AtLeast bool
}

/** Survey is what Inspect learned about what a site offers, so that the right
 * way to build its index set can be chosen.
 *
 * Fields:
 *   SiteRoot (string)        — the folder that holds /.well-known/
 *   WellKnown ([]WellKnownFile) — each file looked for under /.well-known/
 *   Index (*Found)           — the published index, nil when the site publishes none
 *   IndexNote (string)       — why there is no index, empty when there is one
 *   Sitemaps ([]Listing)     — the sitemaps found: those the host's robots.txt names, else
 *                              sitemap.xml or sitemap.xml.gz in the folder or at the host root
 *   OpenSearch (string)      — the address of an OpenSearch description, "" when there is none
 *   Feeds ([]Listing)        — the RSS, Atom and JSON feeds found
 *   Documents (Estimate)     — how many documents there are, from the outline, else a sitemap, else the feeds
 */
type Survey struct {
	SiteRoot   string
	WellKnown  []WellKnownFile
	Index      *Found
	IndexNote  string
	Sitemaps   []Listing
	OpenSearch string
	Feeds      []Listing
	Documents  Estimate
}

// Nothing reports a site with no way to build from: no index, no outline, no
// sitemap and no feed.
func (s *Survey) Nothing() bool {
	if s.Index != nil || len(s.Sitemaps) > 0 || len(s.Feeds) > 0 {
		return false
	}
	for _, w := range s.WellKnown {
		if w.Name == "toc.opml" && w.Found {
			return false
		}
	}
	return true
}

/** Inspect asks a site what it offers: the files under /.well-known/, a published
 * index, sitemaps (named by the host's robots.txt, else sitemap.xml or sitemap.xml.gz
 * in the folder, then at the host root), an OpenSearch
 * description (a Link header or a link on the home page, else /opensearch.xml),
 * feeds (links on the home page, else the usual paths), and a guess at the
 * number of documents. It only reads, and only the site's own origin.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the requests
 *   opts (fetch.Options)  — the fetcher's options; SameOrigin is always on
 *   addr (string)         — a site address
 *
 * Returns:
 *   *Survey — what was found; Nothing says when that is no way to build from
 *   error   — a data error (index.IsDataError) for a cmarkfind.json or manifest that is wrong; a wrapped fetch.ErrUnavailable when the site cannot be reached
 *
 * Example:
 *   s, err := remote.Inspect(ctx, fetch.Options{}, "https://example.org/")
 */
func Inspect(ctx context.Context, opts fetch.Options, addr string) (*Survey, error) {
	root, err := SiteRoot(addr)
	if err != nil {
		return nil, err
	}
	s := &Survey{SiteRoot: root}
	opts.SameOrigin = true
	base, _ := url.Parse(root)

	// the index first: it is the one answer that can be a data error or "cannot be reached"
	f, err := Discover(ctx, opts, root)
	switch {
	case err == nil:
		s.Index = f
	case errors.Is(err, ErrNoIndex):
		s.IndexNote = err.Error()
	default:
		return nil, err
	}

	var tocCount int
	for _, name := range wellKnownFiles {
		w := WellKnownFile{Name: name, Address: root + ".well-known/" + name}
		body, ok := get(ctx, opts, w.Address, maxSmall)
		w.Found = ok
		if ok && name == "toc.opml" {
			if doc, err := toc.Parse(body, w.Address); err == nil {
				tocCount = len(doc.Entries())
			}
		}
		s.WellKnown = append(s.WellKnown, w)
	}

	home, links, hasHome := getPage(ctx, opts, root)
	var feedHrefs []string
	if hasHome {
		for _, l := range pageLinks(home) {
			links = append(links, l)
		}
	}
	for _, l := range links {
		target := resolve(base, l.href)
		if target == "" || !sameHost(base, target) {
			continue
		}
		switch {
		case l.rel == "search" && strings.Contains(l.typ, "opensearchdescription") && s.OpenSearch == "":
			s.OpenSearch = target
		case l.rel == "alternate" && isFeedType(l.typ):
			feedHrefs = append(feedHrefs, target)
		}
	}
	if s.OpenSearch == "" {
		if b, ok := get(ctx, opts, root+"opensearch.xml", maxSmall); ok && bytes.Contains(b, []byte("OpenSearchDescription")) {
			s.OpenSearch = root + "opensearch.xml"
		}
	}

	s.Sitemaps = sitemaps(ctx, opts, root)

	if len(feedHrefs) == 0 {
		for _, p := range []string{"feed.xml", "rss.xml", "atom.xml", "index.xml", "feed.json"} {
			feedHrefs = append(feedHrefs, root+p)
		}
	}
	seen := map[string]bool{}
	for _, h := range feedHrefs {
		if seen[h] {
			continue
		}
		seen[h] = true
		if b, ok := get(ctx, opts, h, maxSmall); ok {
			if n, isFeed := countFeed(b); isFeed {
				s.Feeds = append(s.Feeds, Listing{Address: h, Count: n, AtLeast: true})
			}
		}
	}

	total, atLeast := 0, false
	for _, m := range s.Sitemaps {
		total += m.Count
		atLeast = atLeast || m.AtLeast || m.Problem != ""
	}
	switch {
	case tocCount > 0:
		s.Documents = Estimate{Count: tocCount, Source: "toc.opml"}
	case total > 0:
		s.Documents = Estimate{Count: total, Source: "sitemap", AtLeast: atLeast}
	case len(s.Feeds) > 0:
		most := 0
		for _, fd := range s.Feeds {
			most = max(most, fd.Count)
		}
		s.Documents = Estimate{Count: most, Source: "feed", AtLeast: true}
	}
	return s, nil
}

// get reads one address: its body, and false for anything but a 2xx.
func get(ctx context.Context, opts fetch.Options, href string, limit int64) ([]byte, bool) {
	opts.MaxBody = limit
	res, err := fetch.New(opts).Get(ctx, href, "*/*")
	if err != nil || res.Status < 200 || res.Status > 299 {
		return nil, false
	}
	return res.Body, true
}

// getPage reads the home page and the Link headers of the answer.
func getPage(ctx context.Context, opts fetch.Options, root string) ([]byte, []pageLink, bool) {
	opts.MaxBody = maxSmall
	res, err := fetch.New(opts).Get(ctx, root, "text/html,*/*")
	if err != nil || res.Status < 200 || res.Status > 299 {
		return nil, nil, false
	}
	var ls []pageLink
	for _, l := range res.Links {
		for _, r := range l.Rel {
			ls = append(ls, pageLink{rel: strings.ToLower(r), typ: strings.ToLower(l.Type), href: l.Target})
		}
	}
	return res.Body, ls, true
}

type pageLink struct{ rel, typ, href string }

var (
	linkTag = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	attrRe  = regexp.MustCompile(`(?is)\b(rel|type|href)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
)

// pageLinks reads the <link> tags of an HTML page's head.
func pageLinks(page []byte) []pageLink {
	if len(page) > 64<<10 {
		page = page[:64<<10]
	}
	var out []pageLink
	for _, tag := range linkTag.FindAll(page, -1) {
		var l pageLink
		for _, m := range attrRe.FindAllSubmatch(tag, -1) {
			v := string(m[2]) + string(m[3]) + string(m[4])
			switch strings.ToLower(string(m[1])) {
			case "rel":
				l.rel = strings.ToLower(strings.TrimSpace(v))
			case "type":
				l.typ = strings.ToLower(v)
			case "href":
				l.href = strings.TrimSpace(v)
			}
		}
		if l.href != "" {
			out = append(out, l)
		}
	}
	return out
}

func isFeedType(t string) bool {
	return strings.Contains(t, "rss+xml") || strings.Contains(t, "atom+xml") || strings.Contains(t, "feed+json") || strings.Contains(t, "application/json")
}

func resolve(base *url.URL, ref string) string {
	u, err := base.Parse(ref)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	u.Fragment = ""
	return u.String()
}

func sameHost(base *url.URL, addr string) bool {
	u, err := url.Parse(addr)
	return err == nil && u.Scheme == base.Scheme && u.Host == base.Host
}

// sitemaps finds the sitemaps the host's robots.txt names (RFC 9309: it is at
// the host root), else the first of sitemap.xml and sitemap.xml.gz in the
// folder, then at the host root, and counts the addresses in the folder.
func sitemaps(ctx context.Context, opts fetch.Options, root string) []Listing {
	folder, _ := url.Parse(root)
	host := folder.ResolveReference(&url.URL{Path: "/"})
	var named []string
	if b, ok := get(ctx, opts, host.String()+"robots.txt", maxSmall); ok {
		for _, line := range strings.Split(string(b), "\n") {
			if k, v, found := strings.Cut(strings.TrimSpace(line), ":"); found && strings.EqualFold(strings.TrimSpace(k), "sitemap") {
				if t := resolve(host, strings.TrimSpace(v)); t != "" && sameHost(host, t) {
					named = append(named, t)
				}
			}
		}
	}
	r := &sitemapReader{ctx: ctx, opts: opts, folder: folder, seen: map[string]bool{}}
	if len(named) > 0 {
		for _, c := range named {
			r.read(c, true)
		}
		return r.out
	}
	for _, c := range []string{root + "sitemap.xml", root + "sitemap.xml.gz", host.String() + "sitemap.xml", host.String() + "sitemap.xml.gz"} {
		if r.read(c, false); len(r.out) > 0 {
			break
		}
	}
	return r.out
}

// sitemapReader collects the listings of the sitemaps of one folder.
type sitemapReader struct {
	ctx    context.Context
	opts   fetch.Options
	folder *url.URL
	seen   map[string]bool
	out    []Listing
}

// read adds the listing of the sitemap at addr, and one for each of its
// children that cannot be read. A named sitemap was said to be there, so
// anything wrong with it is listed; a guessed address that holds no sitemap
// (a 404, or a page served for any path) is not.
func (r *sitemapReader) read(addr string, named bool) {
	if r.seen[addr] {
		return
	}
	r.seen[addr] = true
	m, there := r.load(addr, named)
	if !there {
		return
	}
	at := len(r.out)
	r.out = append(r.out, Listing{}) // its place, before its children's
	l := Listing{Address: addr, Problem: m.problem}
	l.Count, l.Outside = r.count(m.urls)
	l.AtLeast = m.problem != "" && l.Count > 0
	for i, child := range m.children {
		if i == maxChildren {
			l.AtLeast = true
			break
		}
		t := resolve(r.folder, child)
		if t == "" || !sameHost(r.folder, t) {
			l.AtLeast = true
			continue
		}
		c, _ := r.load(t, true)
		n, outside := r.count(c.urls)
		l.Count += n
		l.Outside += outside
		if c.problem != "" || len(c.children) > 0 { // an index inside an index is not followed
			l.AtLeast = true
		}
		if c.problem != "" {
			r.out = append(r.out, Listing{Address: t, Problem: c.problem})
		}
	}
	r.out[at] = l
}

// load fetches and reads one sitemap. there is false when nothing is to be
// said about addr.
func (r *sitemapReader) load(addr string, named bool) (m sitemap, there bool) {
	opts := r.opts
	opts.MaxBody = maxSitemap
	tooLarge := sitemap{problem: fmt.Sprintf("over %d MiB", maxSitemap>>20)}
	res, err := fetch.New(opts).Get(r.ctx, addr, "*/*")
	switch {
	case errors.Is(err, fetch.ErrTooLarge):
		return tooLarge, true
	case err != nil:
		return sitemap{problem: err.Error()}, named
	case res.Status < 200 || res.Status > 299:
		return sitemap{problem: fmt.Sprintf("HTTP %d", res.Status)}, named
	}
	body := res.Body
	zipped := len(body) > 1 && body[0] == 0x1f && body[1] == 0x8b
	if zipped {
		zr, err := gzip.NewReader(bytes.NewReader(body))
		if err == nil {
			body, err = io.ReadAll(io.LimitReader(zr, maxSitemap+1))
		}
		if err != nil {
			return sitemap{problem: "bad gzip data: " + err.Error()}, true
		}
		if len(body) > maxSitemap {
			return tooLarge, true
		}
	}
	m = readSitemap(body)
	if !m.isSitemap {
		return sitemap{problem: "not a sitemap"}, named || zipped
	}
	return m, true
}

// count splits the addresses of a sitemap into those in the folder and those
// outside it. A site at the host root counts them all. The scheme is not
// compared: a sitemap often gives https addresses for a site read over http.
func (r *sitemapReader) count(urls []string) (in, outside int) {
	if r.folder.Path == "/" {
		return len(urls), 0
	}
	for _, a := range urls {
		u, err := url.Parse(a)
		if err == nil && strings.EqualFold(u.Host, r.folder.Host) && strings.HasPrefix(u.Path, r.folder.Path) {
			in++
		} else {
			outside++
		}
	}
	return in, outside
}

// sitemap is what one sitemap file holds, or why it cannot be read.
type sitemap struct {
	isSitemap bool     // its root element is urlset or sitemapindex
	urls      []string // the <loc> of each <url> of a urlset ("" when it has none)
	children  []string // the <loc> of each <sitemap> of a sitemap index
	problem   string
}

// readSitemap reads a urlset or a sitemap index. What was read before a fault
// in the XML is kept, with the problem.
func readSitemap(b []byte) (m sitemap) {
	dec := xml.NewDecoder(bytes.NewReader(b))
	dec.Strict = false
	var inURL, inSitemap, inLoc, first = false, false, false, true
	var loc strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			if err != io.EOF && m.isSitemap {
				m.problem = "not well formed XML"
			}
			return m
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if first {
				first = false
				if m.isSitemap = t.Name.Local == "urlset" || t.Name.Local == "sitemapindex"; !m.isSitemap {
					return m
				}
			}
			switch t.Name.Local {
			case "url":
				inURL = true
				loc.Reset()
			case "sitemap":
				inSitemap = true
				loc.Reset()
			case "loc":
				// image:loc and the like are in other namespaces
				inLoc = (inURL || inSitemap) && !strings.Contains(t.Name.Space, "sitemap-")
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "url":
				m.urls = append(m.urls, strings.TrimSpace(loc.String()))
				inURL = false
			case "sitemap":
				if a := strings.TrimSpace(loc.String()); a != "" {
					m.children = append(m.children, a)
				}
				inSitemap = false
			case "loc":
				inLoc = false
			}
		case xml.CharData:
			if inLoc {
				loc.Write(t)
			}
		}
	}
}

// countFeed counts the items of an RSS or Atom feed or a JSON Feed; isFeed is
// false for anything else.
func countFeed(b []byte) (n int, isFeed bool) {
	trim := bytes.TrimSpace(b)
	if len(trim) > 0 && trim[0] == '{' {
		var j struct {
			Version string            `json:"version"`
			Items   []json.RawMessage `json:"items"`
		}
		if json.Unmarshal(trim, &j) != nil || !strings.Contains(j.Version, "jsonfeed") {
			return 0, false
		}
		return len(j.Items), true
	}
	dec := xml.NewDecoder(bytes.NewReader(b))
	dec.Strict = false
	first := true
	for {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				return n, isFeed
			}
			return n, isFeed
		}
		if t, ok := tok.(xml.StartElement); ok {
			if first {
				first = false
				switch t.Name.Local {
				case "rss", "feed", "RDF":
					isFeed = true
				default:
					return 0, false
				}
			}
			if t.Name.Local == "item" || t.Name.Local == "entry" {
				n++
			}
		}
	}
}
