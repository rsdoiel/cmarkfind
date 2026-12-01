package corpus

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"time"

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
 *   *FillReport — what happened (also when err is not nil); Listed counts the outline
 *   error       — wraps toc.ErrNoOutline, fetch.ErrUnavailable or fetch.ErrForbidden
 *                 when the outline cannot be read; the context's error when
 *                 cancelled; the first page error when some pages failed
 *
 * Example:
 *   r, err := db.FillRemote(ctx, fetch.New(fetch.Options{Pause: time.Second, Robots: true}),
 *       "https://example.org/.well-known/toc.opml", toc.Limits{})
 */
func (d *DB) FillRemote(ctx context.Context, f *fetch.Fetcher, tocURL string, lim toc.Limits) (*FillReport, error) {
	rep, err := d.fillRemote(ctx, f, tocURL, lim)
	return d.afterFill(ctx, rep, err)
}

func (d *DB) fillRemote(ctx context.Context, f *fetch.Fetcher, tocURL string, lim toc.Limits) (*FillReport, error) {
	if err := d.refuseRemoteSet(ctx, tocURL); err != nil {
		return nil, err
	}
	if f == nil {
		f = page.Fetcher()
	}
	l, err := toc.NewFinderWith(f).Pages(ctx, tocURL, lim)
	if err != nil {
		return nil, err
	}
	rep := &FillReport{Complete: l.Complete, Listed: len(l.Pages)}
	now := time.Now().UTC().Format(time.RFC3339)

	var firstErr error
	fail := func(err error) {
		rep.Failed++
		if firstErr == nil {
			firstErr = err
		}
	}
	present := map[string]bool{}
	for _, p := range l.Pages {
		if err := ctx.Err(); err != nil {
			rep.Complete = false
			return rep, err
		}
		// What is stored for the page: its text's hash, whether it is gone and
		// whether its front matter was read. A failed page stays as it is.
		var hash, goneAt, meta string
		exists := true
		err := d.sql.QueryRowContext(ctx, `SELECT hash, gone_at, meta FROM pages WHERE address = ?`, p.URL).Scan(&hash, &goneAt, &meta)
		if errors.Is(err, sql.ErrNoRows) {
			exists = false
		} else if err != nil {
			return rep, classify(err)
		}
		gone := goneAt != ""
		keep := exists && !gone // what "present" means if this page fails
		res, err := f.GetIf(ctx, p.URL, page.Accept, fetch.Validators{})
		switch {
		case errors.Is(err, fetch.ErrForbidden):
			rep.Forbidden++
			present[p.URL] = keep
			continue
		case err != nil:
			fail(err)
			present[p.URL] = keep
			continue
		}
		switch {
		case res.Status == 404 || res.Status == 410:
			rep.Missing++
			continue
		case res.Status < 200 || res.Status > 299:
			fail(&statusError{p.URL, res.Status})
			present[p.URL] = keep
			continue
		}
		if !page.IsMarkdown(res.ContentType, pathOf(p.URL)) {
			rep.Skipped++
			continue
		}
		pg, err := page.Parse(res.Body)
		if err != nil {
			fail(err)
			present[p.URL] = keep
			continue
		}
		present[p.URL] = true
		sum := sha256.Sum256(res.Body)
		newHash := hex.EncodeToString(sum[:])
		if exists && hash == newHash && !gone && meta != "" {
			rep.Unchanged++ // the same text: nothing is written
			continue
		}
		title := pg.Title()
		if title == "" {
			title = firstHeading(pg.Body)
		}
		if title == "" {
			title = p.Title
		}
		pub := metaStr(pg, "pubDate")
		if pub == "" {
			pub = metaStr(pg, "date")
		}
		if err := upsert(ctx, d.sql, stored{address: p.URL, site: tocURL, tier: "toc", title: title, desc: descriptionOf(pg),
			pub: pub, body: pg.Body, hash: newHash, etag: res.ETag, lastModified: res.LastModified, now: now, checked: stamp(), meta: metaJSON(pg)}); err != nil {
			return rep, classify(err)
		}
		if exists {
			rep.Updated++
		} else {
			rep.Added++
		}
	}
	if ctx.Err() != nil {
		rep.Complete = false
		return rep, ctx.Err()
	}
	if l.Complete {
		tx, err := d.sql.BeginTx(ctx, nil)
		if err != nil {
			return rep, classify(err)
		}
		defer tx.Rollback()
		n, err := markGone(ctx, tx, tocURL, present, now)
		if err != nil {
			return rep, classify(err)
		}
		rep.Gone = n
		if err := tx.Commit(); err != nil {
			return rep, classify(err)
		}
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
