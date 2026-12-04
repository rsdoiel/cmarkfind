package corpus

// An index set built from the links of a Markdown document (cmarkfind DR-0033):
// `indexer build -name NAME FILE.md`. The name and the file are kept in the
// collections table, as a folder's are; the pages keep their own addresses.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	pubindex "github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/page"
	"github.com/rsdoiel/markdownweb/toc"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// maxLinkDocument is the largest document of links read.
const maxLinkDocument = 8 << 20

/** PageFailure is a linked page that was not read, and why.
 *
 * Fields:
 *   Address (string) — the link
 *   Why (string)     — what happened, or that it was not asked for
 *
 * Example:
 *   for _, f := range rep.Failures { fmt.Println(f.Address, f.Why) }
 */
type PageFailure struct{ Address, Why string }

/** DroppedHost is a host a build from a document stopped asking, while it went
 * on with the others.
 *
 * Fields:
 *   Host (string)      — the host, with its port when that is not the default
 *   Why (string)       — the answer that ended it
 *   NotAsked ([]string) — the links left unasked, in the document's order
 *
 * Example:
 *   for _, h := range rep.Dropped { fmt.Println(h.Host, len(h.NotAsked)) }
 */
type DroppedHost struct {
	Host, Why string
	NotAsked  []string
}

// documentLinks is the http and https addresses a Markdown document links to,
// in its order, each once, a fragment left off. The document is read as GitHub
// Flavored Markdown, so a bare address is a link. Images are not. Task lists
// are left out: goldmark's takes a link titled "x" or blank for a checkbox,
// and a checkbox holds no link of its own.
func documentLinks(body []byte) []string {
	doc := goldmark.New(goldmark.WithExtensions(extension.Linkify, extension.Table, extension.Strikethrough)).Parser().Parse(text.NewReader(body))
	var out []string
	seen := map[string]bool{}
	add := func(dest string) {
		u, err := url.Parse(strings.TrimSpace(dest))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return
		}
		u.Fragment, u.RawFragment = "", ""
		if a := u.String(); !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch l := n.(type) {
		case *ast.Image:
			return ast.WalkSkipChildren, nil
		case *ast.Link:
			add(string(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(l.Destination)))))
		case *ast.AutoLink:
			if l.AutoLinkType == ast.AutoLinkURL {
				add(string(l.URL(body)))
			}
		}
		return ast.WalkContinue, nil
	})
	return out
}

// hostOf is the host an address is counted and dropped under, as
// fetch.Fetcher.Bar names it: case ignored, a default port counted as none.
func hostOf(addr string) string {
	u, err := url.Parse(addr)
	if err != nil {
		return addr
	}
	h := strings.ToLower(u.Host)
	switch strings.ToLower(u.Scheme) {
	case "http":
		return strings.TrimSuffix(h, ":80")
	case "https":
		return strings.TrimSuffix(h, ":443")
	}
	return h
}

// answerer is the address that gave an answer, or failed to: after a redirect
// it is not the one asked for.
func answerer(asked string, res *fetch.Result, err error) string {
	var stop *fetch.StopError
	var ue *url.Error
	switch {
	case res != nil && res.FinalURL != "":
		return res.FinalURL
	case errors.As(err, &stop):
		return stop.URL
	case errors.As(err, &ue):
		return ue.URL
	}
	return asked
}

// readDocument reads a document of links.
func readDocument(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s is not a file", ErrBadAddress, path)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxLinkDocument+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxLinkDocument {
		return nil, fmt.Errorf("%w: %s is over 8 MiB", fetch.ErrTooLarge, path)
	}
	return b, nil
}

/** FillLinks makes the index set name from the pages the Markdown document file
 * links to (cmarkfind DR-0033): every http and https link, each once, images
 * not. Only the linked page is read. Each keeps its own address.
 *
 * The pause and robots.txt apply to each host. An answer that would stop the
 * build of a site (429, 503, a robots.txt that cannot be read, 3 other failures
 * in a row) drops only the host that gave it: nothing more is asked of it,
 * redirects to it included, and the other hosts go on. robots.txt answers stop
 * only when f has fetch.Options.StrictRobots.
 *
 * The set is what this run read: a page that failed is missing until a later
 * build reads it. When no page was read and some failed, a held set is kept.
 * When robots.txt allows none of the links, or the document has none, a held
 * set is removed. The file is remembered under name while the set exists.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the build; nothing is written then
 *   f (*fetch.Fetcher)    — the polite fetcher; a new run of it is used; nil is page.Fetcher's
 *   name (string)         — the set's name; see ValidCollectionName
 *   file (string)         — the Markdown document, at most 8 MiB
 *   lim (toc.Limits)      — Pages caps the links read; the other limits are not used
 *
 * SetBuildProgress follows the build.
 *
 * Returns:
 *   *FillReport — what happened, with Failures and Dropped; nil when the
 *                 document could not be read or the name is not usable
 *   error       — ErrBadCollectionName; ErrCollectionRoot when the name belongs
 *                 to another path; an fs error for a missing file;
 *                 fetch.ErrTooLarge; the first failure when some pages failed;
 *                 fetch.ErrForbidden when robots.txt allows none of the links;
 *                 the context's error; database errors
 *
 * Example:
 *   r, err := db.FillLinks(ctx, fetch.New(fetch.Options{Pause: time.Second, Robots: true, StrictRobots: true}),
 *       "bookmarks", "/home/me/bookmarks.md", toc.Limits{})
 */
func (d *DB) FillLinks(ctx context.Context, f *fetch.Fetcher, name, file string, lim toc.Limits) (*FillReport, error) {
	if !ValidCollectionName(name) {
		return nil, fmt.Errorf("%w: %q (1 to 40 of a-z, 0-9, - and _, starting with a letter or digit)", ErrBadCollectionName, name)
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}
	var stored string
	err = d.sql.QueryRowContext(ctx, `SELECT root FROM collections WHERE name = ?`, name).Scan(&stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, classify(err)
	}
	if err == nil && stored != abs {
		return nil, fmt.Errorf("%w: %s holds %s (delete it first to give it another)", ErrCollectionRoot, name, stored)
	}
	src, err := readDocument(abs)
	if err != nil {
		return nil, err
	}
	doc, err := page.Parse(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", abs, err)
	}
	links := documentLinks([]byte(doc.Body))
	rep := &FillReport{FromLinks: true, Complete: true}
	if lim.Pages > 0 && len(links) > lim.Pages {
		links, rep.Complete = links[:lim.Pages], false
	}
	rep.Listed = len(links)
	if f == nil {
		f = page.Fetcher()
	}
	pages, firstErr := d.readLinks(ctx, f.NewRun(), links, rep)
	if err := ctx.Err(); err != nil {
		rep.Complete = false
		return rep, err
	}
	if len(pages) == 0 && rep.Failed > 0 { // nothing to make a set of, and the next run may do better
		rep.NothingRead = true
		var n int
		if err := d.sql.QueryRowContext(ctx, `SELECT count(*) FROM sets WHERE site = ?`, name).Scan(&n); err != nil {
			return rep, classify(err)
		}
		rep.Kept = n > 0
		return rep, firstErr
	}
	if len(pages) > 0 && d.progress != nil {
		d.progress(BuildProgress{Phase: PhaseIndexing, Done: rep.Listed, Total: rep.Listed, Read: len(pages), Missing: rep.Missing, Failed: rep.Failed, Forbidden: rep.Forbidden, Skipped: rep.Skipped})
	}
	if err := d.replaceSet(ctx, name, pages, rep, false); err != nil {
		return rep, err
	}
	if len(pages) > 0 {
		_, err = d.sql.ExecContext(ctx, `INSERT OR IGNORE INTO collections(name, root, added_at) VALUES (?, ?, ?)`, name, abs, stamp())
	} else {
		_, err = d.sql.ExecContext(ctx, `DELETE FROM collections WHERE name = ?`, name)
	}
	if err != nil {
		return rep, classify(err)
	}
	if firstErr == nil && rep.Listed > 0 && rep.Forbidden == rep.Listed {
		return rep, &noLinkAllowedError{file: abs, listed: rep.Listed, removed: rep.Gone > 0}
	}
	return rep, firstErr
}

// readLinks asks for each link, dropping the hosts whose answers say to, and
// returns the pages read and the first failure.
func (d *DB) readLinks(ctx context.Context, f *fetch.Fetcher, links []string, rep *FillReport) ([]setPage, error) {
	var pages []setPage
	var first error
	runs := map[string]*pubindex.Failures{} // by host
	dropped := map[string]int{}             // host to its place in rep.Dropped
	follow := &follower{tell: d.progress, p: BuildProgress{Phase: PhasePages, Total: len(links)}}
	dealt := func(n *int) {
		follow.p.Done++
		*n++
		follow.say()
	}
	fail := func(addr string, err error) {
		rep.Failed++
		rep.Failures = append(rep.Failures, PageFailure{addr, err.Error()})
		if first == nil {
			first = err
		}
		dealt(&follow.p.Failed)
	}
	if len(links) > 0 && ctx.Err() == nil {
		follow.say()
	}
	for _, addr := range links {
		if ctx.Err() != nil {
			break
		}
		if i, ok := dropped[hostOf(addr)]; ok {
			rep.Dropped[i].NotAsked = append(rep.Dropped[i].NotAsked, addr)
			fail(addr, notAskedError(rep.Dropped[i].Host))
			continue
		}
		res, err := f.GetIf(ctx, addr, page.Accept, fetch.Validators{})
		if ctx.Err() != nil {
			break
		}
		if errors.Is(err, fetch.ErrBarred) && !errors.Is(err, fetch.ErrStopped) { // a redirect to a dropped host
			follow.asked(addr, res)
			fail(addr, err)
			continue
		}
		if errors.Is(err, fetch.ErrForbidden) {
			rep.Forbidden++
			dealt(&follow.p.Forbidden)
			continue
		}
		follow.asked(addr, res)
		from := answerer(addr, res, err)
		host := hostOf(from)
		if host != hostOf(addr) {
			delete(runs, hostOf(addr)) // it answered, with a redirect
		}
		if runs[host] == nil {
			runs[host] = &pubindex.Failures{}
		}
		if err == nil && res.Status == http.StatusNotAcceptable { // it has no Markdown to give
			delete(runs, host) // an answer, not a failure
			rep.Skipped++
			dealt(&follow.p.Skipped)
			continue
		}
		if stop := runs[host].Note(from, res, err); stop != nil {
			if berr := f.Bar(from); berr == nil {
				dropped[host] = len(rep.Dropped)
				rep.Dropped = append(rep.Dropped, DroppedHost{Host: host, Why: stop.Error()})
			}
			fail(addr, stop)
			continue
		}
		switch {
		case err != nil:
			fail(addr, err)
		case res.Status == 404 || res.Status == 410:
			rep.Missing++
			dealt(&follow.p.Missing)
		case res.Status < 200 || res.Status > 299:
			fail(addr, &statusError{addr, res.Status})
		case !page.IsMarkdown(res.ContentType, pathOf(res.FinalURL)):
			rep.Skipped++
			dealt(&follow.p.Skipped)
		default:
			pg, perr := page.Parse(res.Body)
			if perr != nil {
				fail(addr, fmt.Errorf("%s: %w", addr, perr))
				continue
			}
			sum := sha256.Sum256(res.Body)
			pages = append(pages, newSetPage(addr, pg.Title(), pg, hex.EncodeToString(sum[:])))
			dealt(&follow.p.Read)
		}
	}
	return pages, first
}

// notAskedError is a link left unasked because its host was dropped.
type notAskedError string

func (e notAskedError) Error() string { return "not asked: " + string(e) + " was dropped" }

func (e notAskedError) Unwrap() error { return fetch.ErrUnavailable }

// noLinkAllowedError is a build from a document whose every link robots.txt
// keeps out.
type noLinkAllowedError struct {
	file    string
	listed  int
	removed bool // an index set was held
}

func (e *noLinkAllowedError) Error() string {
	s := fmt.Sprintf("robots.txt allows none of the %d links in %s", e.listed, e.file)
	if e.listed == 1 {
		s = "robots.txt does not allow the only link in " + e.file
	}
	if e.removed {
		s += "; the index set was removed"
	}
	return s
}

func (e *noLinkAllowedError) Unwrap() error { return fetch.ErrForbidden }
