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
 * Returns:
 *   *FillReport — what happened, also when err is not nil, except nil when the
 *                 outlines could not be read or the fill stopped at one; Listed
 *                 counts the outline
 *   error       — wraps toc.ErrNoOutline, fetch.ErrUnavailable or fetch.ErrForbidden
 *                 when the outline cannot be read; fetch.ErrStopped when the
 *                 fill stopped; the context's error when
 *                 cancelled; the first page error when some pages failed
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
	finder.Watch = run.Note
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
	var pages []setPage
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
		switch {
		case errors.Is(err, fetch.ErrForbidden):
			rep.Forbidden++
			continue
		case err != nil:
			fail(err)
			continue
		}
		switch {
		case res.Status == 404 || res.Status == 410:
			rep.Missing++
			continue
		case res.Status < 200 || res.Status > 299:
			fail(&statusError{p.URL, res.Status})
			continue
		}
		if !page.IsMarkdown(res.ContentType, pathOf(p.URL)) {
			rep.Skipped++
			continue
		}
		pg, err := page.Parse(res.Body)
		if err != nil {
			fail(err)
			continue
		}
		sum := sha256.Sum256(res.Body)
		pages = append(pages, newSetPage(p.URL, p.Title, pg, hex.EncodeToString(sum[:])))
	}
	if err := ctx.Err(); err != nil {
		rep.Complete = false
		return rep, err
	}
	if err := d.replaceSet(ctx, tocURL, pages, rep, true); err != nil {
		return rep, err
	}
	return rep, firstErr
}

// statusError is a page that answered with a status that is neither success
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
