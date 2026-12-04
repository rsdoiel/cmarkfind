package corpus

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"

	pubindex "github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/page"
	"github.com/rsdoiel/markdownweb/toc"
)

/** FillRemote reads the pages a table of contents on the web lists, every one
 * of them, and stores them under the addresses it lists, tier "toc". Every
 * request goes through f: its pause, User-Agent and robots.txt choice apply.
 * Every page is asked for in full, whether or not it was read before; a page
 * whose text is unchanged is not written again.
 *
 * The fill stops, and writes nothing, at an outline or page answered 429 or 503
 * (after the fetcher has waited out what it may) and after 3 other failures in a
 * row, outlines and pages counted together; a success, a 404 or a 410 starts
 * that count again.
 *
 * An include that cannot be read counts in Failed as a page does, so the set is
 * not written; one answered 404 or 410 is not there, and its pages are gone.
 *
 * A page the server says is not there (404, 410), or that is not Markdown, or
 * that the outline no longer lists, is marked gone, but only when the outline
 * was read in full and the fill was not cancelled. A page that fails (network,
 * server error, too large, bad front matter) is counted in Failed and its
 * stored copy stays. The network is not held inside a database transaction:
 * each page is written as it arrives.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the fill; a cancelled fill marks nothing gone
 *   f (*fetch.Fetcher)    — the polite fetcher; nil uses page.Fetcher's
 *   tocURL (string)       — the outline's address, normally <site>/.well-known/toc.opml
 *   lim (toc.Limits)      — bounds on the outline walk; zero is the defaults
 *
 * SetBuildProgress follows the fill.
 *
 * Returns:
 *   *FillReport — what happened, also when err is not nil, except nil when the
 *                 outlines could not be read or the fill stopped at one; Listed
 *                 counts the outline
 *   error       — wraps toc.ErrNoOutline, fetch.ErrUnavailable or fetch.ErrForbidden
 *                 when the outline cannot be read; fetch.ErrStopped when the
 *                 fill stopped; fetch.ErrForbidden also when robots.txt allows
 *                 none of the listed pages, and then a held index set has been
 *                 removed; the context's error when
 *                 cancelled; the first error when some pages or includes failed
 *
 * Example:
 *   r, err := db.FillRemote(ctx, fetch.New(fetch.Options{Pause: time.Second, Robots: true}),
 *       "https://example.org/.well-known/toc.opml", toc.Limits{})
 */
func (d *DB) FillRemote(ctx context.Context, f *fetch.Fetcher, tocURL string, lim toc.Limits) (*FillReport, error) {
	return d.fillRemote(ctx, f, tocURL, lim)
}

func (d *DB) fillRemote(ctx context.Context, f *fetch.Fetcher, tocURL string, lim toc.Limits) (*FillReport, error) {
	if err := d.refuseRemoteSet(ctx, tocURL); err != nil {
		return nil, err
	}
	if f == nil {
		f = page.Fetcher()
	}
	var run pubindex.Failures // outlines and pages are one run
	finder := toc.NewFinderWith(f)
	answers := map[string]includeAnswer{}
	follow := &follower{tell: d.progress, p: BuildProgress{Phase: PhaseOutline}}
	finder.Watch = func(addr string, res *fetch.Result, err error) error {
		answers[addr] = includeAnswer{res, err}
		stop := run.Note(addr, res, err)
		if stop == nil && ctx.Err() == nil && !errors.Is(err, fetch.ErrForbidden) {
			follow.asked(addr, res)
			follow.say()
		}
		return stop
	}
	l, err := finder.Pages(ctx, tocURL, lim)
	if err != nil {
		return nil, err
	}
	rep := &FillReport{Complete: l.Complete, Listed: len(l.Pages)}
	var firstErr error
	fail := func(err error) {
		rep.Failed++
		if firstErr == nil {
			firstErr = err
		}
	}
	for _, s := range l.Skipped {
		if s.Reason != toc.SkipUnavailable && s.Reason != toc.SkipNotOutline {
			continue // a rule or a limit left it out
		}
		if err := answers[s.Address].failure(s.Address); err != nil {
			fail(err)
		}
	}
	var pages []setPage
	// page counts one listed page as dealt with, by the outcome n points to
	dealt := func(n *int) {
		follow.p.Done++
		*n++
		follow.say()
	}
	follow.p.Phase, follow.p.Total = PhasePages, len(l.Pages)
	if ctx.Err() == nil {
		follow.say()
	}
	for _, p := range l.Pages {
		if err := ctx.Err(); err != nil {
			rep.Complete = false
			return rep, err
		}
		res, err := f.GetIf(ctx, p.URL, page.Accept, fetch.Validators{})
		if stop := run.Note(p.URL, res, err); stop != nil {
			// nothing is written, so a held index set stays as it was
			rep.Failed++
			rep.Complete = false
			rep.Stopped = true
			return rep, stop
		}
		if err := ctx.Err(); err != nil { // cancelled while asking: the page was not dealt with
			rep.Complete = false
			return rep, err
		}
		if !errors.Is(err, fetch.ErrForbidden) {
			follow.asked(p.URL, res)
		}
		switch {
		case errors.Is(err, fetch.ErrForbidden):
			rep.Forbidden++
			dealt(&follow.p.Forbidden)
			continue
		case err != nil:
			fail(err)
			dealt(&follow.p.Failed)
			continue
		}
		switch {
		case res.Status == 404 || res.Status == 410:
			rep.Missing++
			dealt(&follow.p.Missing)
			continue
		case res.Status < 200 || res.Status > 299:
			fail(&statusError{p.URL, res.Status})
			dealt(&follow.p.Failed)
			continue
		}
		if !page.IsMarkdown(res.ContentType, pathOf(p.URL)) {
			rep.Skipped++
			dealt(&follow.p.Skipped)
			continue
		}
		pg, err := page.Parse(res.Body)
		if err != nil {
			fail(err)
			dealt(&follow.p.Failed)
			continue
		}
		sum := sha256.Sum256(res.Body)
		pages = append(pages, newSetPage(p.URL, p.Title, pg, hex.EncodeToString(sum[:])))
		dealt(&follow.p.Read)
	}
	if err := ctx.Err(); err != nil {
		rep.Complete = false
		return rep, err
	}
	if rep.Failed == 0 && len(pages) > 0 { // otherwise replaceSet writes no index
		follow.p.Phase = PhaseIndexing
		follow.say()
	}
	if err := d.replaceSet(ctx, tocURL, pages, rep, true); err != nil {
		return rep, err
	}
	if firstErr == nil && rep.Listed > 0 && rep.Forbidden == rep.Listed {
		// with no page read, replaceSet has dropped a held index set: its pages are gone
		return rep, &noneAllowedError{listed: rep.Listed, removed: rep.Gone > 0}
	}
	return rep, firstErr
}

// noneAllowedError is a fill of a site whose robots.txt allows none of the
// pages its outline lists.
type noneAllowedError struct {
	listed  int
	removed bool // an index set was held
}

func (e *noneAllowedError) Error() string {
	s := fmt.Sprintf("robots.txt allows none of the %d pages toc.opml lists", e.listed)
	if e.listed == 1 {
		s = "robots.txt does not allow the only page toc.opml lists"
	}
	if e.removed {
		s += "; the index set was removed"
	}
	return s
}

func (e *noneAllowedError) Unwrap() error { return fetch.ErrForbidden }

// includeAnswer is what came of asking for an outline.
type includeAnswer struct {
	res *fetch.Result
	err error
}

// failure is why an include that was not read counts as failed: nil for one the
// server says is not there, whose pages are then gone.
func (a includeAnswer) failure(addr string) error {
	switch {
	case a.err != nil:
		return a.err
	case a.res == nil:
		return fmt.Errorf("%w: %s was not read", fetch.ErrUnavailable, addr)
	case a.res.Status == 404 || a.res.Status == 410:
		return nil
	case a.res.Status != 200:
		return &statusError{addr, a.res.Status}
	}
	return fmt.Errorf("%w: %s is not an outline", fetch.ErrData, addr)
}

// statusError is a page or outline that answered with a status that is neither success
// nor "not there".
type statusError struct {
	addr   string
	status int
}

func (e *statusError) Error() string { return fmt.Sprintf("%s: HTTP status %d", e.addr, e.status) }

func (e *statusError) Unwrap() error { return fetch.ErrUnavailable }

// pathOf returns the path of an address, for guessing a page's kind from its name.
func pathOf(addr string) string {
	if u, err := url.Parse(addr); err == nil {
		return u.Path
	}
	return addr
}
