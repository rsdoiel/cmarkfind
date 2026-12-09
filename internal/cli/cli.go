package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rsdoiel/cmarkfind"
	"github.com/rsdoiel/cmarkfind/corpus"
	"github.com/rsdoiel/cmarkfind/internal/render"
	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/toc"
)

const appName = "cmarkfind"

/** DefaultDB returns where the corpus lives when neither -db nor CMARKFIND_DB
 * names it: cmarkfind/corpus.db in the user's data directory
 * ($XDG_DATA_HOME or ~/.local/share on Linux, ~/Library/Application Support on
 * macOS, %LocalAppData% on Windows).
 *
 * Returns:
 *   string — the path
 *
 * Example:
 *   p := cli.DefaultDB() // "/home/me/.local/share/cmarkfind/corpus.db"
 */
func DefaultDB() string { return corpus.DefaultPath() }

// out carries where a verb writes and whether it is in JSON mode.
type out struct {
	stdout, stderr io.Writer
	json           bool
	fileFrom       string        // where the index file's path came from (corpus.Locate)
	probing        bool          // verbFlags: stop at parse and keep the FlagSet
	probed         *flag.FlagSet // the FlagSet parse was asked to read
}

/** Run runs the command line and returns the exit code (cmarkfind DR-0002).
 *
 * Parameters:
 *   args ([]string)    — the command line without the program name
 *   stdout (io.Writer) — results
 *   stderr (io.Writer) — errors, warnings and the search count
 *
 * Returns:
 *   int — the exit code
 *
 * Example:
 *   os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
 */
func Run(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return RunContext(ctx, args, stdout, stderr)
}

/** RunContext is Run with a context that ends a long-running verb (fill
 * -every); Run passes one cancelled by Ctrl-C.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the verb
 *   args ([]string)       — the command line without the program name
 *   stdout (io.Writer)    — results
 *   stderr (io.Writer)    — errors, warnings and the search count
 *
 * Returns:
 *   int — the exit code
 *
 * Example:
 *   code := cli.RunContext(ctx, []string{"indexer", "build", addr}, os.Stdout, os.Stderr)
 */
func RunContext(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	o := &out{stdout: stdout, stderr: stderr}
	var dbFlag, dirFlag string
	help := func() {
		fmt.Fprint(stdout, cmarkfind.FmtHelp(HelpText, appName, cmarkfind.Version, cmarkfind.ReleaseDate, cmarkfind.ReleaseHash))
	}
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		name, val, hasVal := strings.Cut(strings.TrimLeft(args[0], "-"), "=")
		switch name {
		case "help", "h":
			help()
			return ExitOK
		case "version":
			fmt.Fprintf(stdout, "%s %s %s\n", appName, cmarkfind.Version, cmarkfind.ReleaseHash)
			return ExitOK
		case "license":
			fmt.Fprint(stdout, strings.TrimLeft(cmarkfind.LicenseText, "\n"))
			return ExitOK
		case "json":
			b := true
			if hasVal {
				v, err := strconv.ParseBool(val)
				if err != nil {
					return o.fail(fmt.Errorf("%w: -json takes true or false, not %q", ErrUsage, val))
				}
				b = v
			}
			o.json = b
			args = args[1:]
			continue
		case "db":
			args = args[1:]
			if !hasVal {
				if len(args) == 0 {
					return o.fail(fmt.Errorf("%w: -db needs a file", ErrUsage))
				}
				val, args = args[0], args[1:]
			}
			dbFlag = val
			continue
		case "dir":
			args = args[1:]
			if !hasVal {
				if len(args) == 0 {
					return o.fail(fmt.Errorf("%w: -dir needs a directory", ErrUsage))
				}
				val, args = args[0], args[1:]
			}
			dirFlag = val
			continue
		}
		return o.fail(fmt.Errorf("%w: unknown option %s", ErrUsage, args[0]))
	}
	if len(args) == 0 {
		return o.fail(fmt.Errorf("%w: no verb (%s)", ErrUsage, verbList()))
	}
	dbFile, why := corpus.Locate(dbFlag, dirFlag)
	o.fileFrom = why
	verb, rest := args[0], args[1:]
	switch verb {
	case "help":
		if len(rest) == 0 {
			help()
			return ExitOK
		}
		asJSON := false
		var topic string
		for _, a := range rest {
			if a == "-json" || a == "--json" {
				asJSON = true
			} else if topic == "" {
				topic = a
			} else {
				return o.fail(fmt.Errorf("%w: help takes one topic", ErrUsage))
			}
		}
		o.json = o.json || asJSON
		if topic == "" {
			help()
			return ExitOK
		}
		return o.fail(helpTopic(stdout, topic, o.json))
	case "index":
		return o.fail(fmt.Errorf("%w: there is no index verb; did you mean indexer (build, validate, list)?", ErrUsage))
	}
	if v, ok := findVerb(verb); ok && v.run != nil {
		return o.fail(v.run(o, ctx, dbFile, rest))
	}
	return o.fail(fmt.Errorf("%w: unknown verb %q (%s)", ErrUsage, verb, verbList()))
}

// fail reports err (one line on standard error, and in JSON mode an object on
// standard output) and returns its exit code; nil is exit 0.
func (o *out) fail(err error) int {
	code, class := Classify(err)
	if err == nil || errors.Is(err, ErrNoMatch) {
		return code
	}
	fmt.Fprintf(o.stderr, "%s: %s\n", appName, strings.ReplaceAll(err.Error(), "\n", " "))
	if o.json {
		b, _ := json.Marshal(map[string]any{"error": err.Error(), "class": class, "code": code})
		fmt.Fprintf(o.stdout, "%s\n", b)
	}
	return code
}

// flags makes a FlagSet that reports its errors as usage errors, not output.
func flags(name string, o *out) (*flag.FlagSet, *bool) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	j := fs.Bool("json", false, "")
	return fs, j
}

func parse(fs *flag.FlagSet, args []string, o *out, j *bool) error {
	if o.probing {
		o.probed = fs
		return errProbed
	}
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w: %s %v", ErrUsage, fs.Name(), err)
	}
	o.json = o.json || *j // -json before the verb is global; after it, the verb's own
	return nil
}

// openExisting opens a corpus that must already exist.
func openExisting(path string) (*corpus.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("no index sets at %s: %w", path, err)
	}
	return corpus.Open(path)
}

func (o *out) build(ctx context.Context, dbFile string, args []string) error {
	fset, j := flags("indexer build", o)
	pause := fset.Duration("pause", time.Second, "")
	maxPages := fset.Int("max-pages", 0, "")
	name := fset.String("name", "", "")
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	named := false
	fset.Visit(func(f *flag.Flag) { named = named || f.Name == "name" })
	if fset.NArg() < 1 || fset.NArg() > 2 {
		return fmt.Errorf("%w: indexer build takes a SOURCE, a folder or an http(s) address, and for a folder the SITE-URL it is published at", ErrUsage)
	}
	if *maxPages < 0 {
		return fmt.Errorf("%w: -max-pages must not be negative", ErrUsage)
	}
	if *pause < minPause {
		return fmt.Errorf("%w: -pause must be at least %s", ErrUsage, minPause)
	}
	src := fset.Arg(0)
	siteURL := ""
	if fset.NArg() == 2 {
		siteURL = fset.Arg(1)
	}
	lim := toc.Limits{Pages: *maxPages}
	remote, tocURL, err := source(src)
	if err != nil {
		return err
	}
	if siteURL != "" {
		if remote {
			return fmt.Errorf("%w: SITE-URL is for a folder; a web site's addresses are its own", ErrUsage)
		}
		if _, err := corpus.ParseSiteURL(siteURL); err != nil {
			return fmt.Errorf("%w: SITE-URL: %v", ErrUsage, err)
		}
	}
	if named {
		switch {
		case remote:
			return fmt.Errorf("%w: -name is for a folder of Markdown files, not a web site", ErrUsage)
		case siteURL != "":
			return fmt.Errorf("%w: -name and SITE-URL do not go together: an index set built from a folder with -name has no published address", ErrUsage)
		case !corpus.ValidCollectionName(*name):
			return fmt.Errorf("%w: -name %q: 1 to 40 of a-z, 0-9, - and _, starting with a letter or digit", ErrUsage, *name)
		}
	}
	links := false // with -name, a file is a document of links
	if !remote {
		st, err := os.Stat(src)
		if err != nil {
			return err
		}
		links = named && st.Mode().IsRegular()
		if !st.IsDir() && !links {
			return fmt.Errorf("%w: %s is not a folder; indexer build takes a site's folder or an address, or with -name a folder or a Markdown file of links", ErrUsage, src)
		}
	}
	// The default directory gets a configuration file when the build makes it.
	newDefault := false
	if o.fileFrom == "default" {
		_, err := os.Stat(filepath.Dir(dbFile))
		newDefault = errors.Is(err, fs.ErrNotExist)
	}
	if err := os.MkdirAll(filepath.Dir(dbFile), 0o755); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return err
		}
		return fmt.Errorf("%w: %v", ErrCantCreate, err)
	}
	if newDefault {
		if _, _, err := writeConfig(filepath.Dir(dbFile)); err != nil {
			return err
		}
	}
	db, err := corpus.Open(dbFile)
	if err != nil {
		if errors.Is(err, corpus.ErrSchema) || errors.Is(err, corpus.ErrLocked) || errors.Is(err, fs.ErrPermission) {
			return err
		}
		return fmt.Errorf("%w: %v", ErrCantCreate, err)
	}
	defer db.Close()
	if links {
		return o.buildLinks(ctx, db, *name, src, lim, *pause)
	}
	if named {
		rep, err := db.FillCollection(ctx, *name, src, lim)
		if rep != nil {
			o.report(rep)
		}
		o.indexWarnings(db)
		return err
	}
	if !remote {
		rep, err := db.FillLocalWith(ctx, src, lim, corpus.FillOptions{SiteURL: siteURL})
		if rep != nil {
			o.report(rep)
			if rep.Placeholder > 0 {
				fmt.Fprintf(o.stderr, "%s: warning: %d pages are indexed under http://site.local/ because the outline lists relative links; give the published address as the second argument, SITE-URL\n", appName, rep.Placeholder)
			}
		}
		o.indexWarnings(db)
		return err
	}
	fs, _, err := db.ReadFetchSettings(ctx) // robots and user-agent are settings, not options
	if err != nil {
		return err
	}
	f := fetch.New(fetch.Options{UserAgent: userAgentOf(fs), Pause: *pause, Robots: fs.Robots, StrictRobots: true, Sleep: pauseSleep})
	view := o.newBuildView()
	db.SetBuildProgress(view.show)
	rep, err := db.FillRemote(ctx, f, tocURL, lim)
	view.end()
	if errors.Is(err, corpus.ErrRemoteSet) { // the set is made from a published index; a fill is not for it
		return negative("%v", err)
	}
	if rep != nil {
		o.report(rep)
	}
	o.indexWarnings(db)
	return err
}

// buildLinks builds the index set name from the links of the document file,
// over the web, with the settings and the pace of a web build.
func (o *out) buildLinks(ctx context.Context, db *corpus.DB, name, file string, lim toc.Limits, pause time.Duration) error {
	fs, _, err := db.ReadFetchSettings(ctx) // robots and user-agent are settings, not options
	if err != nil {
		return err
	}
	f := fetch.New(fetch.Options{UserAgent: userAgentOf(fs), Pause: pause, Robots: fs.Robots, StrictRobots: true, Sleep: pauseSleep})
	view := o.newBuildView()
	db.SetBuildProgress(view.show)
	rep, err := db.FillLinks(ctx, f, name, file, lim)
	view.end()
	if rep != nil {
		o.report(rep)
	}
	o.indexWarnings(db)
	return err
}

// source says whether src names a site on the web, and gives the address of its
// outline; for a folder it gives the absolute path, which is how a local site
// is stored.
func source(src string) (remote bool, key string, err error) {
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		u, err := url.Parse(src)
		if err != nil || u.Host == "" {
			return false, "", fmt.Errorf("%w: %q is not an address", ErrUsage, src)
		}
		if strings.HasSuffix(u.Path, ".opml") {
			return true, src, nil
		}
		return true, strings.TrimRight(src, "/") + "/.well-known/toc.opml", nil
	}
	abs, err := filepath.Abs(src)
	if err != nil {
		return false, "", fmt.Errorf("%w: %v", ErrUsage, err)
	}
	return false, abs, nil
}

func (o *out) report(r *corpus.FillReport) {
	if o.json {
		m := map[string]any{"added": r.Added, "updated": r.Updated, "unchanged": r.Unchanged, "gone": r.Gone,
			"missing": r.Missing, "failed": r.Failed, "forbidden": r.Forbidden, "skipped": r.Skipped, "listed": r.Listed, "complete": r.Complete}
		if r.FromLinks {
			failures, dropped := []map[string]any{}, []map[string]any{}
			for _, f := range r.Failures {
				failures = append(failures, map[string]any{"address": f.Address, "why": f.Why})
			}
			for _, h := range r.Dropped {
				dropped = append(dropped, map[string]any{"host": h.Host, "why": h.Why, "not_asked": append([]string{}, h.NotAsked...)})
			}
			m["failures"], m["dropped_hosts"], m["kept"] = failures, dropped, r.Kept
		}
		b, _ := json.Marshal(m)
		fmt.Fprintf(o.stdout, "%s\n", b)
		return
	}
	fmt.Fprintf(o.stdout, "added %d, updated %d, unchanged %d, gone %d, missing %d, failed %d, forbidden %d, skipped %d\n",
		r.Added, r.Updated, r.Unchanged, r.Gone, r.Missing, r.Failed, r.Forbidden, r.Skipped)
	for _, f := range r.Failures {
		fmt.Fprintf(o.stdout, "failed %s: %s\n", clean(f.Address), clean(f.Why))
	}
	for _, h := range r.Dropped {
		fmt.Fprintf(o.stdout, "dropped host %s: %s; %d %s not asked\n", clean(h.Host), clean(h.Why), len(h.NotAsked), plural(len(h.NotAsked), "link", "links"))
	}
	switch {
	case r.FromLinks && r.Listed == 0:
		fmt.Fprintln(o.stdout, "the document has no http or https links: there is no index set of it")
	case r.NothingRead && r.Kept:
		fmt.Fprintln(o.stdout, "no page was read: the index set already there is kept")
	case r.NothingRead:
		fmt.Fprintln(o.stdout, "no page was read: no index set was made")
	case r.FromLinks && !r.Complete:
		fmt.Fprintln(o.stdout, "the links were cut short by -max-pages: the index set holds the pages that were read")
	case r.Stopped:
		fmt.Fprintln(o.stdout, "stopped; nothing was written")
	case !r.Complete:
		fmt.Fprintln(o.stdout, "the table of contents was cut short by a limit: the index set holds the pages that were read")
	}
}

func (o *out) search(ctx context.Context, dbFile string, args []string) error {
	return o.runSearch(ctx, dbFile, args, "search", false)
}

// searchSet is search limited to one set: search-set NAME QUERY.
func (o *out) searchSet(ctx context.Context, dbFile string, args []string) error {
	return o.runSearch(ctx, dbFile, args, "search-set", true)
}

// runSearch is search and search-set. With oneSet the first argument names the
// set to search.
func (o *out) runSearch(ctx context.Context, dbFile string, args []string, verb string, oneSet bool) error {
	fset, j := flags(verb, o)
	limit := fset.Int("limit", 10, "")
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	if *limit < 1 {
		return fmt.Errorf("%w: -limit must be at least 1", ErrUsage)
	}
	rest, name := fset.Args(), ""
	if oneSet {
		if len(rest) == 0 {
			return fmt.Errorf("%w: search-set takes a SET and a query", ErrUsage)
		}
		name, rest = rest[0], rest[1:]
	}
	if len(rest) == 0 {
		return fmt.Errorf("%w: %s needs a query", ErrUsage, verb)
	}
	db, err := openExisting(dbFile)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetClient(o.pacedClient(ctx, dbFile)) // a reference may have files to fetch
	opts := corpus.SearchOptions{Limit: *limit}
	if oneSet {
		if opts.Set, err = db.ResolveSet(ctx, name); err != nil {
			return err
		}
	}
	setName := ""
	if oneSet {
		setName = name
	}
	res, err := db.SearchWith(ctx, strings.Join(rest, " "), opts)
	o.indexWarnings(db)
	if errors.Is(err, corpus.ErrAllIgnored) {
		return negative("every index set is ignored; indexer unignore NAME brings one back, or search-set NAME searches one anyway")
	}
	if err != nil {
		return err
	}
	if o.json {
		b, _ := json.Marshal(render.JSON(res))
		fmt.Fprintf(o.stdout, "%s\n", b)
	} else {
		render.Body(o.stdout, res, setName)
		n := len(res.Hits)
		fmt.Fprintf(o.stderr, "%s: %d %s, searched %d %s\n", appName, n, plural(n, "hit", "hits"), res.Searched, plural(res.Searched, "page", "pages"))
	}
	if len(res.Hits) == 0 {
		return ErrNoMatch
	}
	return nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// indexWarnings prints what the corpus's index builds warned about, one line
// each on standard error, after the command that caused the build.
func (o *out) indexWarnings(db *corpus.DB) {
	for _, w := range db.IndexWarnings() {
		fmt.Fprintf(o.stderr, "%s: warning: %s\n", appName, w)
	}
}

// note says something about a negative answer on standard error, not as an error.
func (o *out) note(format string, a ...any) {
	fmt.Fprintf(o.stderr, "%s: %s\n", appName, fmt.Sprintf(format, a...))
}

// deleteName is the set indexer delete means by arg: a set of that very name,
// as list shows it; else a download of that name left unfinished, which a
// manifest address names; else the name indexer build gives arg.
func deleteName(ctx context.Context, db *corpus.DB, arg string) (string, error) {
	src, err := db.SetSource(ctx, arg)
	if err != nil || src != "" {
		return arg, err
	}
	if left, err := db.Unfinished(arg); err != nil || left {
		return arg, err
	}
	_, key, err := source(arg)
	return key, err
}

func (o *out) deleteSet(ctx context.Context, dbFile string, args []string) error {
	fset, j := flags("indexer delete", o)
	all := fset.Bool("all", false, "")
	dry := fset.Bool("dry-run", false, "")
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	if (*all && fset.NArg() != 0) || (!*all && fset.NArg() != 1) {
		return fmt.Errorf("%w: indexer delete takes one INDEX-SET, or -all", ErrUsage)
	}
	db, err := openExisting(dbFile)
	if err != nil {
		return err
	}
	defer db.Close()
	site := ""
	if !*all {
		if isColl, cerr := db.HasCollection(ctx, fset.Arg(0)); cerr != nil {
			return cerr
		} else if isColl {
			site = fset.Arg(0) // a collection is named by its name
		} else {
			if site, err = deleteName(ctx, db, fset.Arg(0)); err != nil {
				return err
			}
		}
	}
	unfinished := false // there is no set, only what a download of it left
	if !*all {
		src, err := db.SetSource(ctx, site)
		if err != nil {
			return err
		}
		if src == "" {
			if unfinished, err = db.Unfinished(site); err != nil {
				return err
			}
		}
	}
	var leftovers []string // unfinished downloads of no set, which -all removes too
	if *all {
		if leftovers, err = db.Leftovers(ctx); err != nil {
			return err
		}
	}
	var n int
	switch {
	case *dry && *all:
		st, serr := db.Stats(ctx)
		if serr != nil {
			return serr
		}
		n = st.Pages
	case *dry:
		n, err = db.CountSite(ctx, site)
	case *all:
		n, err = db.ForgetAll(ctx)
	default:
		n, err = db.Forget(ctx, site)
	}
	o.indexWarnings(db)
	if err != nil {
		return err
	}
	if !*dry {
		for _, dir := range leftovers {
			if err := os.RemoveAll(dir); err != nil {
				return fmt.Errorf("%w: %w", ErrIO, err)
			}
		}
	}
	if o.json {
		res := map[string]any{"deleted": n, "dry_run": *dry}
		if unfinished {
			res["unfinished"] = true
		}
		if len(leftovers) > 0 {
			res["unfinished_downloads"] = len(leftovers)
		}
		b, _ := json.Marshal(res)
		fmt.Fprintf(o.stdout, "%s\n", b)
	} else if unfinished && *dry {
		fmt.Fprintln(o.stdout, "would remove an unfinished download")
	} else if unfinished {
		fmt.Fprintln(o.stdout, "removed an unfinished download")
	} else if *dry {
		fmt.Fprintf(o.stdout, "would delete %d %s\n", n, plural(n, "page", "pages"))
	} else {
		fmt.Fprintf(o.stdout, "deleted %d %s\n", n, plural(n, "page", "pages"))
	}
	if k := len(leftovers); k > 0 && !o.json {
		done := "removed"
		if *dry {
			done = "would remove"
		}
		fmt.Fprintf(o.stdout, "%s %d unfinished %s\n", done, k, plural(k, "download", "downloads"))
	}
	if n == 0 && !*all && !unfinished {
		o.note("no pages from %s", site)
		return ErrNoMatch
	}
	return nil
}
