package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rsdoiel/cmarkfind/corpus"
	"github.com/rsdoiel/cmarkfind/index"
	"github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/toc"
)

// minPause is the least wait between requests to a site, whichever verb asks; a
// longer Crawl-delay raises it.
const minPause = time.Second

// pauseSleep replaces the fetcher's wait in the tests; nil is the real one,
// which a cancelled context ends.
var pauseSleep func(time.Duration)

// pacedClient is the client of the verbs that read a published index, searches
// and the server among them: the
// stored user-agent, the least pause, the Crawl-delay whatever the robots
// setting, and the answers that stop a run. It says on standard error what a
// download is about to take.
func (o *out) pacedClient(ctx context.Context, dbFile string) *remote.Client {
	fs := o.storedSettings(ctx, dbFile)
	c := remote.NewClient(fetch.Options{UserAgent: userAgentOf(fs), Pause: minPause, Robots: true, StrictRobots: true, Sleep: pauseSleep})
	c.Plan = func(_ string, files int, pause time.Duration) {
		fmt.Fprintf(o.stderr, "%s: downloading %d %s, one at a time, at least %s apart: at least %s\n", appName, files, plural(files, "file", "files"), pause, time.Duration(files)*pause)
	}
	return c
}

// storedSettings reads the stored robots and user-agent settings without
// touching the index file; with a file that cannot be read it warns and gives
// the defaults.
func (o *out) storedSettings(ctx context.Context, dbFile string) corpus.FetchSettings {
	s, _, err := corpus.ReadStoredFetchSettings(ctx, dbFile)
	if err != nil {
		fmt.Fprintf(o.stderr, "%s: warning: cannot read the settings in %s: %v; using the defaults\n", appName, dbFile, err)
	}
	return s
}

// httpAddress reports whether s is an http or https address with a host.
func httpAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// remoteError gives the negative answer of the remote package its exit 1.
func remoteError(err error) error {
	if errors.Is(err, remote.ErrNoIndex) {
		return negative("%v", err)
	}
	return err
}

/** indexDiscover is `discover SITE`: it reports where a site's
 * published index is and what its manifest says, and changes nothing: the
 * index file is read for the fetch settings only, and is never made or written.
 */
func (o *out) indexDiscover(ctx context.Context, dbFile string, args []string) error {
	fset, j := flags("discover", o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	if fset.NArg() != 1 {
		return fmt.Errorf("%w: discover takes one site or manifest address", ErrUsage)
	}
	addr := fset.Arg(0)
	if !httpAddress(addr) {
		return fmt.Errorf("%w: %q is not an http or https address", ErrUsage, addr)
	}
	if !remote.IsManifestAddress(addr) {
		fs := o.storedSettings(ctx, dbFile)
		return o.discoverSite(ctx, fetch.Options{UserAgent: userAgentOf(fs), Pause: minPause, Robots: fs.Robots, StrictRobots: true, Sleep: pauseSleep}, addr)
	}
	f, err := o.pacedClient(ctx, dbFile).Discover(ctx, addr)
	if err != nil {
		return remoteError(err)
	}
	if o.json {
		b, _ := json.Marshal(map[string]any{"manifest": f.Manifest, "via": f.Via, "generation": f.Generation, "pages": f.Pages, "built": f.Built})
		fmt.Fprintf(o.stdout, "%s\n", b)
		return nil
	}
	fmt.Fprintf(o.stdout, "manifest %s\nfound by %s\ngeneration %d\npages %d\nbuilt %s\n", f.Manifest, f.Via, f.Generation, f.Pages, f.Built)
	return nil
}

/** indexAdd is `indexer download SITE` and `indexer reference SITE`: it makes a mirror (the published
 * index fetched, verified and stored) or, with -reference, a reference (the
 * manifest stored, the rest fetched at each search) of the index a site
 * publishes. The set is named by the site's outline address, as a fill of the
 * same site would name it, or by the manifest's address when given one.
 */
func (o *out) indexAdd(ctx context.Context, dbFile string, args []string, reference bool) error {
	verb := "download"
	if reference {
		verb = "reference"
	}
	fset, j := flags("indexer "+verb, o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	if fset.NArg() != 1 {
		return fmt.Errorf("%w: indexer %s takes one site or manifest address", ErrUsage, verb)
	}
	addr := fset.Arg(0)
	if !httpAddress(addr) {
		return fmt.Errorf("%w: %q is not an http or https address", ErrUsage, addr)
	}
	client := o.pacedClient(ctx, dbFile)
	found, err := client.Discover(ctx, addr)
	if errors.Is(err, remote.ErrNoIndex) { // a negative answer to discover; add had something to make
		return fmt.Errorf("%w: %v", index.ErrMissing, err)
	}
	if err != nil {
		return err
	}
	name := found.Manifest
	if found.SiteRoot != "" {
		name = found.SiteRoot + ".well-known/toc.opml"
	}
	if err := os.MkdirAll(filepath.Dir(dbFile), 0o755); err != nil {
		return fmt.Errorf("%w: %w", ErrCantCreate, err)
	}
	db, err := corpus.Open(dbFile)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetClient(client)
	source := "mirror"
	if reference {
		source = "reference"
	}
	rs, err := db.AddRemoteSet(ctx, name, source, found.Manifest)
	o.indexWarnings(db)
	if err != nil {
		return err
	}
	if o.json {
		b, _ := json.Marshal(map[string]any{"name": rs.Name, "source": rs.Source, "manifest": rs.Manifest, "generation": rs.Generation, "files": rs.Files, "pages": found.Pages})
		fmt.Fprintf(o.stdout, "%s\n", b)
		return nil
	}
	fmt.Fprintf(o.stdout, "added %s %s\ngeneration %d\npages %d\n", rs.Source, rs.Name, rs.Generation, found.Pages)
	return nil
}

/** indexRefresh is `indexer refresh [SET]`: it reads the manifest of a mirror
 * or reference again (of every one without SET) and acts by generation: a
 * higher one replaces what is held, an equal one changes nothing, a lower one
 * is refused (exit 65). Every set is tried; the exit is the class of the first
 * failure.
 */
func (o *out) indexRefresh(ctx context.Context, dbFile string, args []string) error {
	fset, j := flags("indexer refresh", o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	if fset.NArg() > 1 {
		return fmt.Errorf("%w: indexer refresh takes at most one SET", ErrUsage)
	}
	db, err := openExisting(dbFile)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetClient(o.pacedClient(ctx, dbFile))
	var names []string
	if fset.NArg() == 1 {
		name, err := db.ResolveSet(ctx, fset.Arg(0))
		if err != nil {
			return err
		}
		names = []string{name} // a set built here is refused below, with its name
	} else {
		sets, err := db.Sets(ctx)
		if err != nil {
			return err
		}
		for _, s := range sets {
			if s.Source != "local" {
				names = append(names, s.Name)
			}
		}
	}
	var first error
	rows := []map[string]any{}
	for _, name := range names {
		before := uint64(0)
		if ri, err := db.RemoteInfoOf(ctx, name); err == nil && ri != nil {
			before = ri.Generation
		}
		rs, err := db.RefreshRemoteSet(ctx, name)
		if err != nil {
			if len(names) == 1 {
				return err
			}
			fmt.Fprintf(o.stderr, "%s: %s: %v\n", appName, name, err)
			if first == nil {
				first = err
			}
			rows = append(rows, map[string]any{"name": name, "error": err.Error()})
			continue
		}
		rows = append(rows, map[string]any{"name": name, "source": rs.Source, "generation": rs.Generation, "changed": rs.Changed, "files": rs.Files})
		if o.json {
			continue
		}
		if rs.Changed {
			fmt.Fprintf(o.stdout, "%s: refreshed, generation %d (was %d), %d %s stored\n", name, rs.Generation, before, rs.Files, plural(rs.Files, "file", "files"))
		} else {
			fmt.Fprintf(o.stdout, "%s: current at generation %d\n", name, rs.Generation)
		}
	}
	if o.json {
		b, _ := json.Marshal(map[string]any{"refreshed": rows})
		fmt.Fprintf(o.stdout, "%s\n", b)
	}
	return first
}

/** indexReplace is `indexer replace INDEX-SET`: it makes an index set again
 * from what the index set recorded: a downloaded or referenced one from its
 * manifest (files the held copy has and that match their digests are not
 * fetched), one built from a web site from its outline, and one built from a
 * named folder from that folder. The held index set stays until the new one is
 * whole. An index set built from a folder that is not recorded cannot be
 * replaced: the message says to delete it and build it again.
 */
func (o *out) indexReplace(ctx context.Context, dbFile string, args []string) error {
	fset, j := flags("indexer replace", o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	if fset.NArg() != 1 {
		return fmt.Errorf("%w: indexer replace takes one INDEX-SET", ErrUsage)
	}
	db, err := openExisting(dbFile)
	if err != nil {
		return err
	}
	name, err := db.ResolveSet(ctx, fset.Arg(0))
	if err != nil {
		db.Close()
		return err
	}
	sets, err := db.Sets(ctx)
	if err != nil {
		db.Close()
		return err
	}
	var info corpus.SetInfo
	for _, s := range sets {
		if s.Name == name {
			info = s
		}
	}
	switch {
	case info.Source == "mirror" || info.Source == "reference":
		defer db.Close()
		ri, err := db.RemoteInfoOf(ctx, name)
		if err != nil {
			return err
		}
		client := o.pacedClient(ctx, dbFile)
		if _, err := client.Discover(ctx, ri.Manifest); err != nil {
			if errors.Is(err, remote.ErrNoIndex) {
				return fmt.Errorf("%w: %v", index.ErrMissing, err)
			}
			return err
		}
		db.SetClient(client)
		rs, err := db.ReplaceRemoteSet(ctx, name)
		o.indexWarnings(db)
		if err != nil {
			return err
		}
		if o.json {
			b, _ := json.Marshal(map[string]any{"name": rs.Name, "source": rs.Source, "manifest": rs.Manifest, "generation": rs.Generation, "files": rs.Files})
			fmt.Fprintf(o.stdout, "%s\n", b)
			return nil
		}
		fmt.Fprintf(o.stdout, "replaced %s %s\ngeneration %d\n", rs.Source, rs.Name, rs.Generation)
		return nil
	case info.Root != "": // a named folder of Markdown, or a document of links
		defer db.Close()
		st, err := os.Stat(info.Root)
		if err != nil {
			return err
		}
		if err := db.Stale(ctx, name); err != nil {
			return err
		}
		if st.Mode().IsRegular() {
			return o.buildLinks(ctx, db, name, info.Root, toc.Limits{}, time.Second)
		}
		rep, err := db.FillCollection(ctx, name, info.Root, toc.Limits{})
		if rep != nil {
			o.report(rep)
		}
		o.indexWarnings(db)
		return err
	case httpAddress(name): // built from a web site's outline
		if err := db.Stale(ctx, name); err != nil {
			db.Close()
			return err
		}
		db.Close()
		return o.build(ctx, dbFile, []string{name})
	}
	db.Close()
	return negative("%s was built from a folder that is not recorded; run cmarkfind indexer delete %s, then cmarkfind indexer build FOLDER", name, name)
}

// shownPaths is the disallowed paths the text report lists; -json has them all.
const shownPaths = 20

// robotsLines reports what the host's robots.txt says and what that means for a
// build.
func (o *out) robotsLines(s *remote.Survey) {
	r := s.Robots
	if r == nil { // the survey stopped before it was read
		return
	}
	switch {
	case r.AllForbidden:
		fmt.Fprintf(o.stdout, "robots.txt answered HTTP %d, so nothing may be read\n", r.Status)
	case r.Unparsable:
		fmt.Fprintf(o.stdout, "robots.txt found, but it cannot be parsed and restricts nothing\n")
	case r.Found:
		fmt.Fprintf(o.stdout, "robots.txt found\n")
	case r.Status == 404:
		fmt.Fprintf(o.stdout, "robots.txt not found\n")
	default:
		fmt.Fprintf(o.stdout, "robots.txt not found (HTTP %d)\n", r.Status)
	}
	if !s.Obeyed {
		fmt.Fprintf(o.stdout, "robots.txt is not obeyed (stored setting)\n")
	}
	if r.CrawlDelay > 0 {
		fmt.Fprintf(o.stdout, "robots.txt crawl-delay %s\n", r.CrawlDelay)
	}
	for i, p := range r.Disallow {
		if i == shownPaths {
			n := len(r.Disallow) - i
			fmt.Fprintf(o.stdout, "robots.txt disallows %d more %s\n", n, plural(n, "path", "paths"))
			break
		}
		fmt.Fprintf(o.stdout, "robots.txt disallows %s\n", p)
	}
	if s.TOCDisallowed > 0 {
		fmt.Fprintf(o.stdout, "toc.opml entries disallowed %d of %d\n", s.TOCDisallowed, s.TOCEntries)
	}
	if why := s.BuildRefused(); why != "" {
		fmt.Fprintf(o.stdout, "build refused: %s\n", why)
	}
}

// robotsJSON is robotsLines for -json, with every path.
func robotsJSON(s *remote.Survey) map[string]any {
	r := s.Robots
	paths := func(p []string) []string { return append([]string{}, p...) }
	m := map[string]any{"found": r.Found, "status": r.Status, "obeyed": s.Obeyed, "crawl_delay_seconds": r.CrawlDelay.Seconds(),
		"allow": paths(r.Allow), "disallow": paths(r.Disallow), "toc_entries": s.TOCEntries, "toc_disallowed": s.TOCDisallowed}
	if r.Unparsable {
		m["unparsable"] = true
	}
	if why := s.BuildRefused(); why != "" {
		m["build_refused"] = why
	}
	return m
}

// rateLimitLines writes the rate limit headers of the answers, or that none
// stated one. longWait is a stop for a Retry-After too long to sit out, whose
// headers were not seen: the error gives the wait.
func (o *out) rateLimitLines(s *remote.Survey, longWait bool) {
	for _, l := range s.RateLimits {
		fmt.Fprintf(o.stdout, "rate limit %s: %s (HTTP %d from %s)\n", l.Name, clean(l.Value), l.Status, l.Address)
	}
	if len(s.RateLimits) == 0 && s.Answers > 0 && !longWait {
		fmt.Fprintf(o.stdout, "rate limits not stated in the response headers\n")
	}
}

// rateLimitJSON is rateLimitLines for -json.
func rateLimitJSON(s *remote.Survey) []map[string]any {
	out := []map[string]any{}
	for _, l := range s.RateLimits {
		out = append(out, map[string]any{"name": l.Name, "value": l.Value, "status": l.Status, "address": l.Address})
	}
	return out
}

// roundUp is d in whole units, rounded up, so that a short time is not shown as none.
func roundUp(d, unit time.Duration) time.Duration { return (d + unit - 1) / unit * unit }

// wholeSeconds is an estimated time as it is shown.
func wholeSeconds(d time.Duration) string { return roundUp(d, time.Second).String() }

// costWords are the time of an estimate and what it is made of.
func costWords(c *remote.Cost, atBuild string) string {
	about := "about"
	if c.AtLeast {
		about = "at least"
	}
	return fmt.Sprintf("%s %s (a %s wait and %s for each request%s)", about, wholeSeconds(c.Time), c.Pause, roundUp(c.Request, time.Millisecond), atBuild)
}

// estimateLines writes what a build and a download of the site take.
func (o *out) estimateLines(s *remote.Survey) {
	const atBuild = ", at the default -pause"
	counted := func(n int, atLeast bool, one, many string) string {
		w := fmt.Sprintf("%d %s", n, plural(n, one, many))
		if atLeast {
			w = "at least " + w
		}
		return w
	}
	if c := s.Build; c != nil {
		fmt.Fprintf(o.stdout, "build %s for %s, %s\n", counted(c.Requests, c.AtLeast, "request", "requests"), counted(c.Pages, c.AtLeast, "page", "pages"), costWords(c, atBuild))
	}
	if s.NoBuild != "" {
		fmt.Fprintf(o.stdout, "cannot build: indexer build cannot build this site today: %s\n", s.NoBuild)
	}
	if c := s.AsPages; c != nil {
		least := ""
		if c.AtLeast {
			least = "at least "
		}
		fmt.Fprintf(o.stdout, "as many pages as the %s lists (%s%d) would take %s\n", s.Documents.Source, least, c.Pages, costWords(c, atBuild))
	}
	if c := s.Download; c != nil {
		fmt.Fprintf(o.stdout, "download %s for %s, at least %d bytes, %s with indexer download\n", counted(c.Requests, false, "request", "requests"),
			counted(c.Pages, false, "page", "pages"), s.Index.Bytes+s.Index.ManifestBytes, costWords(c, ""))
	}
}

// estimateJSON adds estimateLines to the -json report.
func estimateJSON(m map[string]any, s *remote.Survey) {
	add := func(key string, c *remote.Cost) map[string]any {
		if c == nil {
			return nil
		}
		e := map[string]any{"pages": c.Pages, "requests": c.Requests, "pause_seconds": c.Pause.Seconds(),
			"request_seconds": c.Request.Seconds(), "seconds": c.Time.Seconds(), "at_least": c.AtLeast}
		m[key] = e
		return e
	}
	add("build_estimate", s.Build)
	add("pages_estimate", s.AsPages)
	if e := add("download_estimate", s.Download); e != nil {
		e["bytes"] = s.Index.Bytes + s.Index.ManifestBytes
	}
	if s.NoBuild != "" {
		m["no_build"] = s.NoBuild
	}
}

// discoverSite is `discover SITE` for a site address: what the site offers (the
// /.well-known/ files, a published index, sitemaps, an OpenSearch description,
// feeds) and a guess at how many documents it has, with the source of the guess.
// It exits 1 when the site offers nothing to build from, or its robots.txt
// allows no way to build; the report is printed when anything was not asked for.
func (o *out) discoverSite(ctx context.Context, opts fetch.Options, addr string) error {
	s, err := remote.Inspect(ctx, opts, addr, func(r *fetch.Rules) {
		pause := opts.Pause
		note := ""
		if opts.Robots {
			if r.CrawlDelay > 30*time.Second {
				return // nothing else will be asked
			}
			pause = max(pause, r.CrawlDelay)
		} else {
			note = "; robots.txt is not obeyed (stored setting)"
		}
		fmt.Fprintf(o.stderr, "%s: waiting at least %s between requests%s\n", appName, pause, note)
	})
	stopped := err != nil && s != nil && errors.Is(err, fetch.ErrStopped)
	if err != nil && !stopped {
		return remoteError(err)
	}
	var answer error
	switch {
	case stopped:
		answer = err
	case s.Blocked():
		answer = negative("robots.txt of %s allows no way to build or download", s.SiteRoot)
	case s.Nothing():
		if len(s.NotAsked) == 0 {
			return negative("%s", s.IndexNote)
		}
		answer = negative("%s", s.IndexNote)
	}
	if o.json {
		m := map[string]any{"site": s.SiteRoot, "opensearch": s.OpenSearch}
		wk := []map[string]any{}
		for _, w := range s.WellKnown {
			m := map[string]any{"name": w.Name, "address": w.Address, "found": w.Found}
			if w.NotAsked {
				m["not_asked"] = true
			}
			wk = append(wk, m)
		}
		m["well_known"] = wk
		if f := s.Index; f != nil {
			m["manifest"], m["via"], m["generation"], m["pages"], m["built"] = f.Manifest, f.Via, f.Generation, f.Pages, f.Built
		}
		listing := func(ls []remote.Listing) []map[string]any {
			out := []map[string]any{}
			for _, l := range ls {
				m := map[string]any{"address": l.Address, "count": l.Count, "at_least": l.AtLeast}
				if l.Outside > 0 {
					m["outside"] = l.Outside
				}
				if l.Problem != "" {
					m["problem"] = l.Problem
				}
				out = append(out, m)
			}
			return out
		}
		m["sitemaps"], m["feeds"] = listing(s.Sitemaps), listing(s.Feeds)
		m["documents"] = map[string]any{"count": s.Documents.Count, "source": s.Documents.Source, "at_least": s.Documents.AtLeast}
		if len(s.NotAsked) > 0 {
			m["not_asked"] = s.NotAsked
		}
		if s.TooSlow {
			m["too_slow"], m["crawl_delay_seconds"] = true, s.Robots.CrawlDelay.Seconds()
		}
		if s.Robots != nil {
			m["robots"] = robotsJSON(s)
		}
		if s.Answers > 0 {
			m["rate_limits"] = rateLimitJSON(s)
		}
		estimateJSON(m, s)
		if stopped {
			m["stopped"] = true
			delete(m, "documents")
		} else if answer != nil {
			m["blocked"] = s.Blocked()
		}
		b, _ := json.Marshal(m)
		fmt.Fprintf(o.stdout, "%s\n", b)
		return answer
	}
	fmt.Fprintf(o.stdout, "site %s\n", s.SiteRoot)
	o.robotsLines(s)
	if s.TooSlow {
		fmt.Fprintf(o.stdout, "robots.txt asks for a Crawl-delay of %s, longer than a build or download waits; nothing else was asked\n", s.Robots.CrawlDelay)
		return answer
	}
	for _, w := range s.WellKnown {
		state := "found"
		switch {
		case w.NotAsked:
			state = "not asked (robots.txt)"
		case !w.Found:
			state = "not found"
		}
		fmt.Fprintf(o.stdout, "well-known %s %s\n", w.Name, state)
	}
	if f := s.Index; f != nil {
		fmt.Fprintf(o.stdout, "manifest %s\nfound by %s\ngeneration %d\npages %d\nbuilt %s\n", f.Manifest, f.Via, f.Generation, f.Pages, f.Built)
	} else if !stopped {
		fmt.Fprintf(o.stdout, "index none\n")
	}
	count := func(n int, atLeast bool) string {
		w := fmt.Sprintf("%d %s", n, plural(n, "document", "documents"))
		if atLeast {
			w = "at least " + w
		}
		return w
	}
	for _, l := range s.Sitemaps {
		var facts []string
		if l.Problem == "" || l.Count > 0 {
			facts = append(facts, count(l.Count, l.AtLeast))
		}
		if l.Outside > 0 {
			facts = append(facts, fmt.Sprintf("%d outside this folder", l.Outside))
		}
		if l.Problem != "" {
			facts = append(facts, "cannot be read: "+l.Problem)
		}
		fmt.Fprintf(o.stdout, "sitemap %s, %s\n", l.Address, strings.Join(facts, ", "))
	}
	if s.OpenSearch != "" {
		fmt.Fprintf(o.stdout, "opensearch %s\n", s.OpenSearch)
	}
	for _, l := range s.Feeds {
		fmt.Fprintf(o.stdout, "feed %s, %s\n", l.Address, count(l.Count, l.AtLeast))
	}
	for _, a := range s.NotAsked {
		if !strings.Contains(a, "/.well-known/") { // those have their own lines
			fmt.Fprintf(o.stdout, "not asked (robots.txt) %s\n", a)
		}
	}
	var stop *fetch.StopError
	o.rateLimitLines(s, errors.As(err, &stop) && stop.RetryAfter > 0)
	if stopped {
		fmt.Fprintf(o.stdout, "stopped; nothing more was asked\n")
		return answer
	}
	if d := s.Documents; d.Source != "" {
		least := ""
		if d.AtLeast {
			least = "at least "
		}
		fmt.Fprintf(o.stdout, "documents %s%d from %s\n", least, d.Count, d.Source)
	} else {
		fmt.Fprintf(o.stdout, "documents unknown\n")
	}
	o.estimateLines(s)
	return answer
}
