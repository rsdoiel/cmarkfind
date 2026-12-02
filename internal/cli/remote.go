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

	"github.com/rsdoiel/cmarkfind"
	"github.com/rsdoiel/cmarkfind/corpus"
	"github.com/rsdoiel/cmarkfind/index"
	"github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/toc"
)

// fetchOptions are the options of the fetcher the remote verbs use: the
// program's User-Agent; remote forces same-origin redirects itself.
func fetchOptions() fetch.Options {
	return fetch.Options{UserAgent: appName + "/" + cmarkfind.Version}
}

// discoverPause is the wait between the requests of a discover, as long as a
// build's default; a longer Crawl-delay raises it.
const discoverPause = time.Second

// discoverSleep waits; the tests replace it.
var discoverSleep = time.Sleep

// discoverSettings reads the stored robots and user-agent settings without
// touching the index file; with a file that cannot be read it warns and gives
// the defaults.
func (o *out) discoverSettings(ctx context.Context, dbFile string) corpus.FetchSettings {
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
	fs := o.discoverSettings(ctx, dbFile)
	opts := fetch.Options{UserAgent: userAgentOf(fs), Pause: discoverPause, Robots: fs.Robots, Sleep: func(d time.Duration) { discoverSleep(d) }}
	if !remote.IsManifestAddress(addr) {
		return o.discoverSite(ctx, opts, addr)
	}
	opts.Robots = false // a manifest is read whatever robots.txt says
	f, err := remote.Discover(ctx, opts, addr)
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
	found, err := remote.Discover(ctx, fetchOptions(), addr)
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
	db.SetFetchOptions(fetchOptions())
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

/** indexReplace is `indexer replace INDEX-SET`: it deletes an index set and makes
 * it again from what the index set recorded: a downloaded or referenced one is
 * fetched again from its manifest (the site is asked first, so an unreachable
 * site leaves the index set as it was), one built from a web site is built
 * again from its outline, and one built from a named folder is read again from
 * that folder. An index set built from a folder that is not recorded cannot be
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
		if _, err := remote.Discover(ctx, fetchOptions(), ri.Manifest); err != nil {
			if errors.Is(err, remote.ErrNoIndex) {
				return fmt.Errorf("%w: %v", index.ErrMissing, err)
			}
			return err
		}
		if _, err := db.Forget(ctx, name); err != nil {
			return err
		}
		db.SetFetchOptions(fetchOptions())
		rs, err := db.AddRemoteSet(ctx, name, info.Source, ri.Manifest)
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
	case info.Root != "": // a named folder of Markdown
		defer db.Close()
		if _, err := db.Forget(ctx, name); err != nil {
			return err
		}
		rep, err := db.FillCollection(ctx, name, info.Root, toc.Limits{})
		if rep != nil {
			o.report(rep)
		}
		o.indexWarnings(db)
		return err
	case httpAddress(name): // built from a web site's outline
		if _, err := db.Forget(ctx, name); err != nil {
			db.Close()
			return err
		}
		db.Close()
		return o.build(ctx, dbFile, []string{name})
	}
	db.Close()
	return negative("%s was built from a folder that is not recorded; run cmarkfind indexer delete %s, then cmarkfind indexer build FOLDER", name, name)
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
	if err != nil {
		return remoteError(err)
	}
	var answer error
	switch {
	case s.Blocked():
		answer = negative("robots.txt of %s allows no way to build", s.SiteRoot)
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
		if answer != nil {
			m["blocked"] = s.Blocked()
		}
		b, _ := json.Marshal(m)
		fmt.Fprintf(o.stdout, "%s\n", b)
		return answer
	}
	fmt.Fprintf(o.stdout, "site %s\n", s.SiteRoot)
	if s.TooSlow {
		fmt.Fprintf(o.stdout, "robots.txt asks for a Crawl-delay of %s, longer than a build waits; nothing else was asked\n", s.Robots.CrawlDelay)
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
	} else {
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
	if d := s.Documents; d.Source != "" {
		least := ""
		if d.AtLeast {
			least = "at least "
		}
		fmt.Fprintf(o.stdout, "documents %s%d from %s\n", least, d.Count, d.Source)
	} else {
		fmt.Fprintf(o.stdout, "documents unknown\n")
	}
	return answer
}
