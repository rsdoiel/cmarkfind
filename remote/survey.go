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
	"time"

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

	defaultMaxCrawlDelay = 30 * time.Second // fetch's, for opts that name none
)

/** WellKnownFile is one file under /.well-known/ that Inspect looked for.
 *
 * Fields:
 *   Name (string)    — the file name, such as toc.opml
 *   Address (string) — where it was looked for
 *   Found (bool)     — whether the site served it
 *   NotAsked (bool)  — robots.txt does not allow it, so it was not asked for
 */
type WellKnownFile struct {
	Name     string
	Address  string
	Found    bool
	NotAsked bool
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
 *   Robots (*fetch.Rules)    — what the host's robots.txt says to the program, obeyed or not
 *   Obeyed (bool)            — the program obeys it (Options.Robots)
 *   TOCEntries (int)         — the pages toc.opml lists
 *   TOCDisallowed (int)      — how many of those on this origin robots.txt does not allow, obeyed or not
 *   TooSlow (bool)           — robots.txt is obeyed and asks for a longer Crawl-delay than a
 *                              build waits, so nothing else was asked and the rest is empty
 *   NotAsked ([]string)      — the addresses robots.txt does not allow, which were not asked for
 *   RateLimits ([]RateLimit) — the rate limit headers of the answers, one for each name, the last sent;
 *                              those of robots.txt, of a redirect and of an answer that was waited out are not seen
 *   Answers (int)            — the answers whose headers were read
 *   Build (*Cost)            — what a build takes at opts.Pause; nil when the survey did not finish,
 *                              robots.txt refuses one, or there is no outline to build from
 *   NoBuild (string)         — why there is no outline to build from, "" otherwise
 *   AsPages (*Cost)          — with NoBuild, what as many pages as a sitemap or feed lists would take
 *   Download (*Cost)         — what downloading the published index takes; nil with no index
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
	Robots     *fetch.Rules
	TooSlow    bool
	NotAsked   []string

	Obeyed        bool
	TOCEntries    int
	TOCDisallowed int

	bound       time.Duration // the longest Crawl-delay a build waits
	noneAllowed bool          // robots.txt is obeyed and allows no page of a toc.opml with no includes

	RateLimits []RateLimit
	Answers    int

	Build    *Cost
	NoBuild  string
	AsPages  *Cost
	Download *Cost
}

/** BuildRefused says why robots.txt would refuse a build of the site.
 *
 * Returns:
 *   string — the reason; "" when robots.txt refuses none, or is not obeyed
 *
 * Example:
 *   if why := s.BuildRefused(); why != "" { fmt.Println("build refused:", why) }
 */
func (s *Survey) BuildRefused() string {
	if s.TooSlow {
		return fmt.Sprintf("the Crawl-delay of %s is over %s", s.Robots.CrawlDelay, s.bound)
	}
	for _, w := range s.WellKnown {
		if w.Name == "toc.opml" && w.NotAsked {
			u, err := url.Parse(w.Address)
			if err != nil {
				return "robots.txt disallows " + w.Address
			}
			return "robots.txt disallows " + u.Path
		}
	}
	if s.noneAllowed {
		if s.TOCEntries == 1 {
			return "robots.txt disallows the only toc.opml entry"
		}
		return fmt.Sprintf("robots.txt disallows all %d toc.opml entries", s.TOCEntries)
	}
	return ""
}

/** Blocked reports whether robots.txt leaves no way to build: it asks for too
 * long a Crawl-delay, or the site has no published index to download and its
 * outline may not be read.
 *
 * Returns:
 *   bool — true when neither a download nor a build can be done
 *
 * Example:
 *   if s.Blocked() { os.Exit(1) }
 */
func (s *Survey) Blocked() bool {
	if s.TooSlow {
		return true
	}
	for _, w := range s.WellKnown {
		if w.Name == "toc.opml" && w.NotAsked {
			return s.Index == nil
		}
	}
	if s.noneAllowed {
		return s.Index == nil
	}
	return false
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
 * feeds (links on the home page, else, when there is neither an outline nor a
 * sitemap, the usual paths), and a guess at the number of documents. It only
 * reads, and only the site's own origin.
 *
 * One fetcher serves the whole survey, so opts.Pause is kept between all its
 * requests and robots.txt is read first and once. With opts.Robots on, a path it
 * does not allow is not asked for and is listed as not asked; cmarkfind.json and
 * the manifest are read whatever it says, as a download reads them.
 *
 * Parameters:
 *   ctx (context.Context)   — cancels the requests
 *   opts (fetch.Options)    — the fetcher's options; SameOrigin is always on
 *   addr (string)           — a site address
 *   watch (...func(*fetch.Rules)) — each is told the rules once they are read, before the next request
 *
 * With opts.StrictRobots an answer that stops a run (a failing robots.txt, a
 * 429 or 503, 3 failures in a row) ends the survey: what was found so far is
 * returned with the error. A 403 on an address the survey only guesses at reads
 * as not there and is not counted.
 *
 * Returns:
 *   *Survey — what was found; Nothing says when that is no way to build from, Blocked when robots.txt is why.
 *             With an error that matches fetch.ErrStopped, only what was found before it
 *   error   — a data error (index.IsDataError) for a cmarkfind.json or manifest that is wrong; a wrapped fetch.ErrUnavailable when the site cannot be reached
 *
 * Example:
 *   s, err := remote.Inspect(ctx, fetch.Options{Pause: time.Second, Robots: true}, "https://example.org/")
 */
func Inspect(ctx context.Context, opts fetch.Options, addr string, watch ...func(*fetch.Rules)) (*Survey, error) {
	root, err := SiteRoot(addr)
	if err != nil {
		return nil, err
	}
	s := &Survey{SiteRoot: root, Obeyed: opts.Robots}
	base, _ := url.Parse(root)
	clock, timedOpts := newStopwatch(ctx, opts)
	c := NewClient(timedOpts)
	c.opts.Sleep = opts.Sleep // the client's own waits end with ctx
	c.saw = s.note
	v := &visit{ctx: ctx, f: c.f, s: s, clock: clock, strict: opts.StrictRobots}

	if s.Robots, err = v.f.Rules(ctx, root); err != nil {
		if errors.Is(err, fetch.ErrStopped) {
			return s, err
		}
		return nil, err
	}
	for _, w := range watch {
		w(s.Robots)
	}
	bound := opts.MaxCrawlDelay
	if bound == 0 {
		bound = defaultMaxCrawlDelay
	}
	s.bound = bound
	if opts.Robots && s.Robots.CrawlDelay > bound {
		s.TooSlow = true
		return s, nil
	}

	// the index first: it is the one answer that can be a data error
	f, pointer, err := discover(ctx, reader{c: c, guess: true}, root)
	switch {
	case err == nil:
		s.Index = f
		v.run = Failures{}
	case errors.Is(err, ErrNoIndex):
		s.IndexNote = err.Error()
		v.run = Failures{}
	case errors.Is(err, fetch.ErrStopped):
		return s, err
	case errors.Is(err, fetch.ErrForbidden): // a Crawl-delay that robots off does not lift
		s.IndexNote = err.Error()
	case v.strict && errors.Is(err, fetch.ErrUnavailable):
		s.IndexNote = err.Error()
		if v.stop = v.run.failed(err); v.stop != nil {
			return s, v.stop
		}
	default:
		return nil, err
	}

	var tocCount int
	var outline *outlineCount
	for _, name := range wellKnownFiles {
		w := WellKnownFile{Name: name, Address: root + ".well-known/" + name}
		if name == "cmarkfind.json" {
			w.Found = pointer // already read to find the index
		} else {
			limit := int64(maxSmall)
			if name == "toc.opml" {
				limit = maxOutline
			}
			body, state := v.get(w.Address, true, limit)
			if state == unasked {
				return s, v.stop
			}
			w.Found, w.NotAsked = state == found, state == notAsked
			if w.Found && name == "toc.opml" {
				if doc, err := toc.Parse(body, w.Address); err == nil {
					n := countOutline(doc, base, s.Robots, opts.Robots)
					outline = &n
					entries := doc.Entries()
					tocCount = len(entries)
					s.TOCEntries, s.TOCDisallowed = tocCount, disallowed(s.Robots, base, entries)
					// an include may list pages that are allowed, and is not followed here
					all := doc.AllPages()
					s.noneAllowed = opts.Robots && tocCount > 0 && len(doc.Includes()) == 0 && disallowed(s.Robots, base, all) == len(all)
				}
			}
		}
		s.WellKnown = append(s.WellKnown, w)
	}

	home, links := v.getPage(root)
	if v.stop != nil {
		return s, v.stop
	}
	var feedHrefs []string
	links = append(links, pageLinks(home)...)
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
		if b, state := v.get(root+"opensearch.xml", true, maxSmall); state == found && bytes.Contains(b, []byte("OpenSearchDescription")) {
			s.OpenSearch = root + "opensearch.xml"
		}
	}

	s.Sitemaps = v.sitemaps(root)
	if v.stop != nil {
		return s, v.stop
	}
	total, atLeast := 0, false
	for _, m := range s.Sitemaps {
		total += m.Count
		atLeast = atLeast || m.AtLeast || m.Problem != ""
	}

	// the usual feed paths are guesses, not worth asking when there is another source
	guessed := len(feedHrefs) == 0
	if guessed && tocCount == 0 && total == 0 {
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
		b, state := v.get(h, guessed, maxSmall)
		if state == unasked {
			return s, v.stop
		}
		if state == found {
			if n, isFeed := countFeed(b); isFeed {
				s.Feeds = append(s.Feeds, Listing{Address: h, Count: n, AtLeast: true})
			}
		}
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
	s.estimate(opts, outline, clock.median())
	return s, nil
}

// disallowed counts the entries on the site's origin that its robots.txt does
// not allow; the rules of other origins are not read.
func disallowed(r *fetch.Rules, base *url.URL, entries []toc.Entry) (n int) {
	for _, e := range entries {
		if u, err := url.Parse(e.URL); err == nil && sameHost(base, e.URL) && !r.Allows(u.RequestURI()) {
			n++
		}
	}
	return n
}

// visit is one survey's fetcher and what it learns.
type visit struct {
	ctx    context.Context
	f      *fetch.Fetcher
	s      *Survey
	clock  *stopwatch
	strict bool     // answers can stop the survey
	run    Failures // the failures in a row
	stop   error    // why nothing more is asked
}

// ask makes one request unless the survey has stopped, and says whether there
// is an answer to read. A 403 on a guessed address is not counted.
func (v *visit) ask(href string, guessed bool, r fetch.Request) (*fetch.Result, error) {
	if v.stop != nil {
		return nil, v.stop
	}
	res, err := v.clock.time(func() (*fetch.Result, error) { return v.f.Do(v.ctx, href, r) })
	v.s.note(res)
	if v.strict && !(guessed && err == nil && res.Status == 403) {
		if v.stop = v.run.Note(href, res, err); v.stop != nil {
			return nil, v.stop
		}
	}
	return res, err
}

// answer is what came of asking for one address.
type answer int

const (
	absent   answer = iota // anything but a 2xx that can be read
	found                  // a 2xx
	notAsked               // robots.txt does not allow it
	unasked                // the survey has stopped
)

// skipped notes an address robots.txt does not allow.
func (v *visit) skipped(href string) { v.s.NotAsked = append(v.s.NotAsked, href) }

// get reads one address, at most limit bytes.
func (v *visit) get(href string, guessed bool, limit int64) ([]byte, answer) {
	res, err := v.ask(href, guessed, fetch.Request{Accept: "*/*", MaxBody: limit})
	switch {
	case v.stop != nil:
		return nil, unasked
	case errors.Is(err, fetch.ErrForbidden):
		v.skipped(href)
		return nil, notAsked
	case err != nil || res.Status < 200 || res.Status > 299:
		return nil, absent
	}
	return res.Body, found
}

// getPage reads the home page and the Link headers of the answer; nothing when
// it cannot be read.
func (v *visit) getPage(root string) ([]byte, []pageLink) {
	res, err := v.ask(root, true, fetch.Request{Accept: "text/html,*/*", MaxBody: maxSmall})
	if errors.Is(err, fetch.ErrForbidden) {
		v.skipped(root)
	}
	if err != nil || res.Status < 200 || res.Status > 299 {
		return nil, nil
	}
	var ls []pageLink
	for _, l := range res.Links {
		for _, r := range l.Rel {
			ls = append(ls, pageLink{rel: strings.ToLower(r), typ: strings.ToLower(l.Type), href: l.Target})
		}
	}
	return res.Body, ls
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
func (v *visit) sitemaps(root string) []Listing {
	folder, _ := url.Parse(root)
	host := folder.ResolveReference(&url.URL{Path: "/"})
	var named []string
	for _, line := range v.s.Robots.Sitemaps {
		if t := resolve(host, strings.TrimSpace(line)); t != "" && sameHost(host, t) {
			named = append(named, t)
		}
	}
	r := &sitemapReader{v: v, folder: folder, seen: map[string]bool{}}
	if len(named) > 0 {
		for _, c := range named {
			r.read(c, true)
		}
	} else {
		for _, c := range []string{root + "sitemap.xml", root + "sitemap.xml.gz", host.String() + "sitemap.xml", host.String() + "sitemap.xml.gz"} {
			if r.read(c, false); len(r.out) > 0 {
				break
			}
		}
	}
	if r.skipped { // what was not read may list more
		for i := range r.out {
			r.out[i].AtLeast = r.out[i].AtLeast || r.out[i].Count > 0
		}
	}
	return r.out
}

// sitemapReader collects the listings of the sitemaps of one folder.
type sitemapReader struct {
	v       *visit
	folder  *url.URL
	seen    map[string]bool
	out     []Listing
	skipped bool // a sitemap was not asked for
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
		c, there := r.load(t, true)
		if !there {
			continue
		}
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
	tooLarge := sitemap{problem: fmt.Sprintf("over %d MiB", maxSitemap>>20)}
	res, err := r.v.ask(addr, !named, fetch.Request{Accept: "*/*", MaxBody: maxSitemap})
	switch {
	case r.v.stop != nil:
		return sitemap{}, false
	case errors.Is(err, fetch.ErrForbidden):
		r.v.skipped(addr)
		r.skipped = true
		return sitemap{}, false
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
