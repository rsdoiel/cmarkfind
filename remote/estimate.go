package remote

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/toc"
)

const (
	maxOutline = 8 << 20 // a toc.opml, as large as a build reads
	buildPages = 10000   // the most pages a build lists (toc.Limits)
	buildFiles = 50      // the most outline files a build reads
)

/** Cost is an estimate of what making an index set from a site takes: the
 * requests, and the time at one request after another, each after the pause and
 * taking what a request took during the survey.
 *
 * Fields:
 *   Pages (int)             — the pages asked for, or held by the published index
 *   Requests (int)          — the requests, robots.txt and the outline or manifest included
 *   Pause (time.Duration)   — the wait before each: the survey's pause, or the Crawl-delay if longer
 *   Request (time.Duration) — the median time a request of the survey took, the wait left out
 *   Time (time.Duration)    — Requests times the sum of Pause and Request
 *   AtLeast (bool)          — Pages, Requests and Time are lower bounds
 *
 * Example:
 *   if c := s.Build; c != nil { fmt.Println(c.Requests, "requests,", c.Time) }
 */
type Cost struct {
	Pages    int
	Requests int
	Pause    time.Duration
	Request  time.Duration
	Time     time.Duration
	AtLeast  bool
}

func cost(pages, requests int, pause, request time.Duration, atLeast bool) *Cost {
	return &Cost{Pages: pages, Requests: requests, Pause: pause, Request: request, Time: time.Duration(requests) * (pause + request), AtLeast: atLeast}
}

// outlineCount is what a build of one toc.opml asks for, as far as that file says.
type outlineCount struct {
	pages    int  // distinct pages on the origin that may be asked for
	includes int  // outlines it includes that may be asked for
	more     bool // it includes outlines, whose pages are not counted
}

// countOutline follows the walk of a build (toc.Finder.Pages) over one file:
// only the outline's own origin, a page once, robots.txt obeyed when it is.
func countOutline(doc *toc.Doc, base *url.URL, r *fetch.Rules, obeyed bool) outlineCount {
	allowed := func(addr string) bool {
		u, err := url.Parse(addr)
		return err == nil && strings.EqualFold(u.Scheme, base.Scheme) && strings.EqualFold(u.Host, base.Host) &&
			(!obeyed || r.Allows(u.RequestURI()))
	}
	var n outlineCount
	seen := map[string]bool{}
	for _, p := range doc.AllPages() {
		if k := toc.Key(p.URL); !seen[k] && allowed(p.URL) {
			seen[k] = true
			n.pages++
		}
	}
	n.pages = min(n.pages, buildPages)
	files := map[string]bool{}
	for _, inc := range doc.Includes() {
		n.more = true
		k, _, _ := strings.Cut(inc, "#")
		if !files[k] && allowed(inc) {
			files[k] = true
		}
	}
	n.includes = min(len(files), buildFiles-1)
	return n
}

// estimate fills in what a build and a download of the surveyed site take.
// outline is nil when no toc.opml could be read as one.
func (s *Survey) estimate(opts fetch.Options, outline *outlineCount, request time.Duration) {
	delayed := max(opts.Pause, s.Robots.CrawlDelay)
	pause := opts.Pause
	if s.Obeyed {
		pause = delayed
	}
	if f := s.Index; f != nil {
		n := f.Files + 2 // the manifest and its files, after robots.txt
		if f.Via != "address" {
			n++ // cmarkfind.json
		}
		// a published index keeps the Crawl-delay whatever the setting
		s.Download = cost(f.Pages, n, delayed, request, false)
	}
	if s.BuildRefused() != "" {
		return
	}
	if outline != nil {
		s.Build = cost(outline.pages, 2+outline.includes+outline.pages, pause, request, outline.more)
		return
	}
	s.NoBuild = "no toc.opml"
	for _, w := range s.WellKnown {
		if w.Name == "toc.opml" && w.Found {
			s.NoBuild = "toc.opml is not an outline"
		}
	}
	if d := s.Documents; d.Source != "" {
		s.AsPages = cost(d.Count, d.Count, pause, request, d.AtLeast)
	}
}

// stopwatch times the requests of one goroutine, leaving out the waits.
type stopwatch struct {
	now   func() time.Time
	slept time.Duration
	took  []time.Duration
}

// newStopwatch makes a stopwatch and the options that let it see the fetcher's waits.
// A wait of the real clock ends, as the fetcher's own does, with ctx.
func newStopwatch(ctx context.Context, opts fetch.Options) (*stopwatch, fetch.Options) {
	w := &stopwatch{now: opts.Now}
	if w.now == nil {
		w.now = time.Now
	}
	sleep := opts.Sleep
	if sleep == nil {
		sleep = func(d time.Duration) {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-t.C:
			case <-ctx.Done():
			}
		}
	}
	opts.Sleep = func(d time.Duration) {
		start := w.now()
		sleep(d)
		w.slept += w.now().Sub(start)
	}
	return w, opts
}

// time runs one request and keeps how long it took when it was answered.
func (w *stopwatch) time(request func() (*fetch.Result, error)) (*fetch.Result, error) {
	start, slept := w.now(), w.slept
	res, err := request()
	if err == nil {
		w.took = append(w.took, max(0, w.now().Sub(start)-(w.slept-slept)))
	}
	return res, err
}

// median is the middle of the times, 0 when there are none.
func (w *stopwatch) median() time.Duration {
	if len(w.took) == 0 {
		return 0
	}
	t := slices.Sorted(slices.Values(w.took))
	return (t[(len(t)-1)/2] + t[len(t)/2]) / 2
}
