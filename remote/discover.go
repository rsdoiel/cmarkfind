package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"

	"github.com/rsdoiel/cmarkfind/index"
	"github.com/rsdoiel/markdownweb/fetch"
)

// ErrNoIndex marks a site that publishes no index (exit 1): the answer is no.
var ErrNoIndex = errors.New("no index is published")

const (
	// PointerPath is the file, beside toc.opml, that names where a site's
	// manifest is (cmarkfind DR-0017 item 5).
	PointerPath = ".well-known/cmarkfind.json"
	// DefaultManifestPath is where a site that has no pointer file publishes it.
	DefaultManifestPath = "cmarkfind/manifest.json"
	maxPointerSize      = 64 << 10
)

/** Found is what Discover learned about a published index.
 *
 * Fields:
 *   Manifest (string)    — the address of manifest.json
 *   Via (string)         — how it was found: "address" (given as one), "cmarkfind.json" or "default"
 *   Generation (uint64)  — the generation the manifest declares
 *   Pages (int)          — the pages the index holds
 *   Built (string)       — when it was built, as the manifest says
 *   SiteRoot (string)    — the site's folder (the one that holds .well-known); empty when given a manifest address
 */
type Found struct {
	Manifest   string
	Via        string
	Generation uint64
	Pages      int
	Built      string
	SiteRoot   string
	// Files is how many files the index has besides its manifest (the files the
	// manifest names, and a page-text file for each page); Bytes is the size of the files
	// the manifest names, so at least what a download fetches (the page-text files'
	// sizes are not listed anywhere); ManifestBytes is the manifest's own size. All are
	// known from the manifest alone, with no further request.
	Files         int
	Bytes         int64
	ManifestBytes int64

	offersSearch bool // cmarkfind.json has a "search" string: said in the message when no index is published
}

/** SiteRoot returns the folder of a site address: the address with any query
 * or fragment dropped and a trailing /.well-known/toc.opml (or
 * /.well-known/cmarkfind.json) removed, and a trailing slash added.
 *
 * Parameters:
 *   addr (string) — an http or https address of a site, its outline or its pointer file
 *
 * Returns:
 *   string — the folder, always ending in "/"
 *   error  — a data error for an address that is not http or https
 *
 * Example:
 *   root, err := remote.SiteRoot("https://example.org/blog/.well-known/toc.opml") // https://example.org/blog/
 */
func SiteRoot(addr string) (string, error) {
	u, err := url.Parse(addr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("%w: %q is not an http or https address", index.ErrData, addr)
	}
	u.RawQuery, u.Fragment, u.RawPath = "", "", ""
	p := u.Path
	for _, tail := range []string{"/.well-known/toc.opml", "/.well-known/cmarkfind.json"} {
		p = strings.TrimSuffix(p, tail)
	}
	if !strings.HasSuffix(p, "/") {
		p += "/"
	}
	u.Path = p
	return u.String(), nil
}

/** IsManifestAddress reports whether addr names a manifest.json (so Discover
 * and Mirror take it as it is and do not look for a pointer file).
 *
 * Parameters:
 *   addr (string) — an address
 *
 * Returns:
 *   bool — true when its path ends in /manifest.json
 *
 * Example:
 *   remote.IsManifestAddress("https://example.org/cmarkfind/manifest.json") // true
 */
func IsManifestAddress(addr string) bool {
	u, err := url.Parse(addr)
	return err == nil && path.Base(u.Path) == "manifest.json"
}

/** OpenIndex opens the index published at a manifest address, reading the
 * manifest alone: no other file is fetched until a search needs it, and every
 * file is checked against the manifest as it is read. It is the one way a client
 * opens a published index; Discover uses it. Nothing is stored.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the requests the index makes, now and at each search
 *   opts (fetch.Options)  — the fetcher's options; SameOrigin is always on
 *   manifestURL (string)  — an http or https address ending in /manifest.json
 *
 * Returns:
 *   *index.Index — the index, to search
 *   error        — index.ErrData for an address that is not a manifest, a manifest that is wrong or needs a feature this program lacks, or a redirect to another origin; index.IsMissing when there is no manifest; a wrapped fetch.ErrUnavailable when the server cannot be reached
 *
 * Example:
 *   ix, err := remote.OpenIndex(ctx, fetch.Options{}, "https://example.org/cmarkfind/manifest.json")
 */
func OpenIndex(ctx context.Context, opts fetch.Options, manifestURL string) (*index.Index, error) {
	ix, _, err := open(ctx, newReader(opts), manifestURL, false)
	return ix, err
}

// open is OpenIndex that also returns the source, which knows the manifest's size.
func open(ctx context.Context, r reader, manifestURL string, guessed bool) (*index.Index, *Source, error) {
	src, err := r.c.source(ctx, manifestURL)
	if err != nil {
		return nil, nil, err
	}
	src.guessed = guessed && r.guess
	ix, err := index.OpenSource(src)
	if err != nil {
		return nil, nil, err
	}
	return ix, src, nil
}

/** Discover finds the manifest of the index a site publishes and reads it (the
 * manifest alone: no other file is fetched, nothing is stored).
 *
 * With a manifest address it reads that. With a site address it asks for
 * /.well-known/cmarkfind.json at the site root and follows it, and only when
 * that file is absent (a 404) tries /cmarkfind/manifest.json. A file that is
 * there and names a manifest that is not is ErrNoIndex naming the address; it
 * does not fall back.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the requests
 *   opts (fetch.Options)  — the fetcher's options; SameOrigin is always on
 *   addr (string)         — a site address or a manifest address
 *
 * Returns:
 *   *Found — what was found
 *   error  — ErrNoIndex; a data error (index.IsDataError) for a pointer file or manifest that is wrong; a wrapped fetch.ErrUnavailable when the server cannot be reached
 *
 * Example:
 *   f, err := remote.Discover(ctx, fetch.Options{}, "https://example.org/")
 */
func Discover(ctx context.Context, opts fetch.Options, addr string) (*Found, error) {
	return NewClient(opts).Discover(ctx, addr)
}

// reader is the Client that reads a pointer file and a manifest, and whether
// their addresses are only guesses of a survey, so a 403 reads as not there.
type reader struct {
	c     *Client
	guess bool
}

func newReader(opts fetch.Options) reader { return reader{c: NewClient(opts)} }

// discover is Discover with a fetcher already made. pointer is true when the
// site served a cmarkfind.json, so that it is not asked for again.
func discover(ctx context.Context, r reader, addr string) (_ *Found, pointer bool, _ error) {
	var found Found
	var manifest string
	if IsManifestAddress(addr) {
		manifest, found.Via = addr, "address"
	} else {
		root, err := SiteRoot(addr)
		if err != nil {
			return nil, pointer, err
		}
		found.SiteRoot = root
		pointed, offersSearch, there, err := readPointer(ctx, r, root)
		pointer = there
		if err != nil {
			return nil, pointer, err
		}
		found.offersSearch = offersSearch
		if pointed != "" {
			manifest, found.Via = pointed, "cmarkfind.json"
		} else {
			manifest, found.Via = root+DefaultManifestPath, "default"
		}
	}
	ix, src, err := open(ctx, r, manifest, found.Via == "default")
	if err == nil {
		r.c.remember(src.base.String()+"manifest.json", src.manifest)
	}
	if err != nil {
		if index.IsMissing(err) {
			if found.Via == "default" {
				if found.offersSearch {
					return nil, pointer, fmt.Errorf("%w at %s: the site offers a search service but no published index (%s names no index, and nothing is at %s)", ErrNoIndex, found.SiteRoot, PointerPath, DefaultManifestPath)
				}
				return nil, pointer, fmt.Errorf("%w at %s (no %s, and nothing at %s)", ErrNoIndex, found.SiteRoot, PointerPath, DefaultManifestPath)
			}
			return nil, pointer, fmt.Errorf("%w: %s is not there (named by %s)", ErrNoIndex, manifest, found.Via)
		}
		return nil, pointer, err
	}
	found.Manifest, found.Generation, found.Pages, found.Built = manifest, ix.Generation(), ix.Count(), ix.Built()
	listed, bytes := ix.Listed()
	found.Files, found.Bytes = listed+ix.Count(), bytes // a page-text file for each page, and the sizes the manifest lists
	found.ManifestBytes = src.ManifestBytes()
	return &found, pointer, nil
}

// readPointer reads root's cmarkfind.json (there says the site served one): "" when there is none (a 404) or it
// names no manifest (a good file with no "index"), the manifest address it
// names otherwise. offersSearch is true when the file has a "search" string.
func readPointer(ctx context.Context, r reader, root string) (pointed string, offersSearch, there bool, err error) {
	href := root + PointerPath
	if err := r.c.admit(ctx, href); err != nil {
		return "", false, false, err
	}
	res, err := r.c.f.Do(ctx, href, fetch.Request{Accept: "application/json", MaxBody: maxPointerSize, SkipRobots: true})
	if stop := r.c.answered(href, res, err); stop != nil {
		return "", false, false, stop
	}
	if err != nil {
		return "", false, false, classify(err)
	}
	switch {
	case res.Status == 404 || res.Status == 410, res.Status == 403 && r.guess:
		return "", false, false, nil
	case res.Status < 200 || res.Status > 299:
		return "", false, false, fmt.Errorf("%w: %s answered HTTP %d", fetch.ErrUnavailable, href, res.Status)
	}
	ref, search, err := pointerIndex(res.Body)
	if err != nil {
		return "", false, true, fmt.Errorf("%w (%s)", err, href)
	}
	if ref == "" {
		return "", search, true, nil // a good file that names no manifest, as if it were absent
	}
	base, _ := url.Parse(href)
	pointed, err = resolvePointer(base, ref)
	return pointed, search, true, err
}

// pointerIndex reads a cmarkfind.json: an object with no repeated key, whose
// other keys are ignored. ref is its "index" string, "" when the key is absent
// (a site that publishes search only, or neither); an "index" that is present
// but not a non-empty string is bad data. search is true when "search" is a
// non-empty string.
func pointerIndex(b []byte) (ref string, search bool, err error) {
	bad := func(why string) (string, bool, error) {
		return "", false, fmt.Errorf("%w: cmarkfind.json %s", index.ErrData, why)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return bad("is not a JSON object")
	}
	seen := map[string]bool{}
	for dec.More() {
		t, err := dec.Token()
		key, ok := t.(string)
		if err != nil || !ok {
			return bad("is not valid JSON")
		}
		if seen[key] {
			return bad(fmt.Sprintf("repeats the key %q", key))
		}
		seen[key] = true
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return bad("is not valid JSON")
		}
		switch key {
		case "index":
			if err := json.Unmarshal(raw, &ref); err != nil || ref == "" {
				return bad("has an \"index\" that is not a non-empty string")
			}
		case "search":
			var v string
			search = json.Unmarshal(raw, &v) == nil && strings.TrimSpace(v) != ""
		}
	}
	if _, err := dec.Token(); err != nil { // the closing brace
		return bad("is not valid JSON")
	}
	if _, err := dec.Token(); err != io.EOF {
		return bad("has more than one value")
	}
	return ref, search, nil
}

// resolvePointer makes the manifest address a pointer names: a same-origin
// path or address, with no query or fragment, no dot segment, no control
// character, ending in manifest.json.
func resolvePointer(base *url.URL, ref string) (string, error) {
	bad := func(why string) (string, error) {
		return "", fmt.Errorf("%w: cmarkfind.json names %q, which is %s", index.ErrData, ref, why)
	}
	for _, r := range ref {
		if r < ' ' || r == 0x7f || r == '\\' {
			return bad("not a plain path or address")
		}
	}
	u, err := url.Parse(ref)
	if err != nil {
		return bad("not an address")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.Opaque != "" || strings.Contains(ref, "?") || strings.Contains(ref, "#") {
		return bad("not a plain path or address")
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == "." || seg == ".." {
			return bad("a path with dot segments")
		}
	}
	r := base.ResolveReference(u)
	if !sameOrigin(base, r) {
		return bad("on another origin")
	}
	if path.Base(r.Path) != "manifest.json" {
		return bad("not a manifest.json")
	}
	return r.String(), nil
}

func sameOrigin(a, b *url.URL) bool {
	port := func(u *url.URL) string {
		if p := u.Port(); p != "" {
			return p
		}
		if u.Scheme == "https" {
			return "443"
		}
		return "80"
	}
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Hostname(), b.Hostname()) && port(a) == port(b)
}
