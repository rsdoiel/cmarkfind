package corpus

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/rsdoiel/markdownweb/page"
	"github.com/rsdoiel/markdownweb/toc"
)

/** FillOptions are the choices of FillLocalWith.
 *
 * Fields:
 *   SiteURL (string) — the address the site is published at, such as
 *     "https://example.org" or "https://example.org/blog/"; every listed page
 *     is stored under it, keeping its path, query and fragment. Empty stores
 *     the addresses as the outline lists them. See ParseSiteURL.
 *
 * Example:
 *   opts := corpus.FillOptions{SiteURL: "https://example.org/"}
 */
type FillOptions struct {
	SiteURL string
}

/** FillReport says what a fill did.
 *
 * Fields:
 *   Added, Updated, Unchanged (int) — pages new, changed (or listed again) and left alone
 *   Gone (int)     — pages stored earlier that the outline no longer lists or has no file for
 *   Missing (int)  — pages the outline lists that have no file, or the server says are not there (skipped)
 *   Failed (int)   — pages, and for FillRemote includes, that could not be read, fetched or parsed (skipped; a stored copy stays)
 *   Forbidden (int) — pages robots.txt keeps out (FillRemote)
 *   Skipped (int)  — pages that answered but are not Markdown (FillRemote)
 *   Listed (int)   — pages the outline lists
 *   Placeholder (int) — pages stored under the placeholder host a relative
 *                     outline link resolves to (FillLocal without a SiteURL)
 *   Complete (bool) — the outline was read in full; false when a limit cut it,
 *                     and then nothing is marked gone
 *   Stopped (bool)  — the site's answers ended the fill and nothing was written (FillRemote)
 *   FromLinks (bool) — the pages are the links of a document (FillLinks); Listed
 *                     counts the links and Complete is false when a limit cut them
 *   NothingRead (bool) — FillLinks read no page and some failed, so nothing was written
 *   Kept (bool)     — with NothingRead, a held index set is still there
 *   Failures ([]PageFailure) — each link that was not read, and why (FillLinks)
 *   Dropped ([]DroppedHost) — the hosts FillLinks stopped asking
 *
 * Example:
 *   fmt.Printf("%d added, %d updated\n", r.Added, r.Updated)
 */
type FillReport struct {
	Added, Updated, Unchanged, Gone, Missing, Failed, Forbidden, Skipped, Listed, Placeholder int
	Complete, Stopped                                                                         bool

	FromLinks, NothingRead, Kept bool
	Failures                     []PageFailure
	Dropped                      []DroppedHost
}

/** FillLocal reads the pages a site on disk lists in its table of contents
 * (root/.well-known/toc.opml) and stores them under their published addresses
 * with tier "own". Nothing is fetched. A page whose file is unchanged since the
 * last fill is not written. Pages stored from this root that the outline no
 * longer lists, or that have no file, are marked gone (only when the outline
 * was read in full). It works in one transaction.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the fill
 *   root (string)         — the site root, a folder
 *   lim (toc.Limits)      — bounds on the outline walk; zero is the defaults
 *
 * Returns:
 *   *FillReport — what happened (also when err is not nil because of Failed files)
 *   error       — wraps toc.ErrNoOutline when the root has no table of contents;
 *                 the first file error when some files failed
 *
 * Example:
 *   r, err := db.FillLocal(ctx, "/home/me/site", toc.Limits{})
 */
func (d *DB) FillLocal(ctx context.Context, root string, lim toc.Limits) (*FillReport, error) {
	return d.FillLocalWith(ctx, root, lim, FillOptions{})
}

/** FillLocalWith is FillLocal with options; only opts.SiteURL is used. With a
 * SiteURL, every page the outline lists is stored under that address (scheme,
 * host and path prefix) whatever address the outline gave it, which is how a
 * folder whose outline lists relative links or the wrong host is stored under
 * the address it is published at.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the fill
 *   root (string)         — the site root, a folder
 *   lim (toc.Limits)      — bounds on the outline walk; zero is the defaults
 *   opts (FillOptions)    — SiteURL: the published address; empty keeps the outline's
 *
 * Returns:
 *   *FillReport — as FillLocal
 *   error       — as FillLocal; wraps ErrSiteURL when opts.SiteURL is not usable
 *
 * Example:
 *   r, err := db.FillLocalWith(ctx, "/home/me/site", toc.Limits{}, corpus.FillOptions{SiteURL: "https://example.org/"})
 */
func (d *DB) FillLocalWith(ctx context.Context, root string, lim toc.Limits, opts FillOptions) (*FillReport, error) {
	var base *url.URL
	if opts.SiteURL != "" {
		var err error
		if base, err = ParseSiteURL(opts.SiteURL); err != nil {
			return nil, err
		}
	}
	return d.fillLocal(ctx, root, lim, base)
}

/** ErrSiteURL is wrapped by ParseSiteURL and FillLocalWith for a published
 * address that is not an http or https address with a host, or that carries a
 * query or a fragment.
 */
var ErrSiteURL = errors.New("not a usable site address")

/** ParseSiteURL checks the address a site is published at.
 *
 * Parameters:
 *   s (string) — an http or https address with a host and, optionally, a path
 *
 * Returns:
 *   *url.URL — the address, its path without a trailing slash
 *   error    — wraps ErrSiteURL
 *
 * Example:
 *   u, err := corpus.ParseSiteURL("https://example.org/blog/") // u.Path == "/blog"
 */
func ParseSiteURL(s string) (*url.URL, error) {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Opaque != "" || u.RawQuery != "" || u.Fragment != "" || strings.Contains(s, "?") || strings.Contains(s, "#") {
		return nil, fmt.Errorf("%w: %q (want http:// or https:// and a host, optionally a path, no query or fragment)", ErrSiteURL, s)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u, nil
}

// placeholderHost is the host markdownweb gives a relative link in a local
// outline.
const placeholderHost = "site.local"

// rebase puts address under base: base's scheme, host and path prefix, then the
// address's own path, query and fragment.
func rebase(address string, base *url.URL) string {
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	u.Scheme, u.Host, u.User = base.Scheme, base.Host, nil
	u.Path = base.Path + u.Path
	u.RawPath = ""
	return u.String()
}

func (d *DB) fillLocal(ctx context.Context, root string, lim toc.Limits, base *url.URL) (*FillReport, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	l, err := toc.NewFinder().PagesLocal(ctx, abs, lim)
	if err != nil {
		return nil, err
	}
	return d.storeLocal(ctx, abs, l, base, &FillReport{})
}

// storeLocal reads the pages of a listing of files on disk and makes them the
// set abs (see replaceSet). rep carries the counts a caller already has; it is
// returned.
func (d *DB) storeLocal(ctx context.Context, abs string, l *toc.Listing, base *url.URL, rep *FillReport) (*FillReport, error) {
	rep.Complete = l.Complete
	var pages []setPage
	var firstErr error
	for _, p := range l.Pages {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		if base != nil {
			p.URL = rebase(p.URL, base)
		}
		if u, err := url.Parse(p.URL); base == nil && err == nil && u.Host == placeholderHost {
			rep.Placeholder++
		}
		rep.Listed++
		if p.Path == "" {
			rep.Missing++
			continue
		}
		pg, err := page.ReadFile(p.Path)
		if err != nil {
			rep.Failed++
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", p.Path, err)
			}
			continue
		}
		sum := sha256.Sum256([]byte(pg.Raw))
		pages = append(pages, newSetPage(p.URL, p.Title, pg, hex.EncodeToString(sum[:])))
	}
	if err := d.replaceSet(ctx, abs, pages, rep, false); err != nil {
		return rep, err
	}
	return rep, firstErr
}

// newSetPage is the document a page read from address makes: the title falls
// back to the first heading, then to the outline's title.
func newSetPage(address, outlineTitle string, pg *page.Page, hash string) setPage {
	title := pg.Title()
	if title == "" {
		title = firstHeading(pg.Body)
	}
	if title == "" {
		title = outlineTitle
	}
	return setPage{address: address, title: title, description: descriptionOf(pg), body: pg.Body, hash: hash, meta: metaJSON(pg)}
}

// descriptionOf is the page's description, or its abstract when it has none.
func descriptionOf(p *page.Page) string {
	if d := metaStr(p, "description"); d != "" {
		return d
	}
	return metaStr(p, "abstract")
}

// metaScalar is the text of one front matter value, "" for what is not a
// scalar. A YAML date is its ISO 8601 text: the day alone when it has no time.
func metaScalar(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case time.Time:
		if x.Hour() == 0 && x.Minute() == 0 && x.Second() == 0 && x.Nanosecond() == 0 {
			return x.Format("2006-01-02")
		}
		return x.Format(time.RFC3339)
	case map[string]any, map[any]any:
		return ""
	case []any:
		return ""
	}
	return fmt.Sprint(v)
}

// metaJSON is a page's top-level front matter as one JSON object: a string stays
// a string, a number, boolean or date is its text, a list is a list of such
// texts, and anything deeper (a map, a list of maps) is dropped. A page with no
// front matter is "{}", which is how the corpus tells it from "not read yet" ("").
func metaJSON(p *page.Page) string {
	out := map[string]any{}
	for k, v := range p.Meta {
		if list, ok := v.([]any); ok {
			var items []string
			for _, e := range list {
				if t := metaScalar(e); t != "" {
					items = append(items, t)
				}
			}
			if len(items) > 0 {
				out[k] = items
			}
			continue
		}
		if t := metaScalar(v); t != "" {
			out[k] = t
		}
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		return "{}"
	}
	return strings.TrimSpace(b.String())
}

func metaStr(p *page.Page, key string) string {
	if v, ok := p.Meta[key]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return ""
}

// firstHeading returns the text of the first "# " line, or "".
func firstHeading(body string) string {
	sc := bufio.NewScanner(strings.NewReader(body))
	for sc.Scan() {
		if t := sc.Text(); strings.HasPrefix(t, "# ") {
			return strings.TrimSpace(t[2:])
		}
	}
	return ""
}
