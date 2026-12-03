package corpus

// Mirror and reference sets (cmarkfind DR-0017): a set whose index is a
// published one. A mirror keeps a verified copy of the index in the set's
// folder; a reference keeps the manifest, and the files its searches have
// fetched. Neither has pages in the corpus.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rsdoiel/cmarkfind/index"
	pubindex "github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
)

var (
	// ErrRemoteSet marks an act that is for a set built here (a fill, a field
	// mapping, a build) done to a mirror or reference set.
	ErrRemoteSet = errors.New("the index set's index is a published one")
	// ErrSetExists marks a name that is already a set (exit 73).
	ErrSetExists = errors.New("an index set of that name exists")
)

// SourceFile is source.json, kept in a mirror's or reference's folder.
type sourceFile struct {
	Manifest   string `json:"manifest"`
	CheckedAt  string `json:"checked_at"`
	Generation uint64 `json:"generation"`
}

/** RemoteSet describes what an add or refresh did.
 *
 * Fields:
 *   Name (string)       — the set
 *   Source (string)     — "mirror" or "reference"
 *   Manifest (string)   — the address of its manifest.json
 *   Generation (uint64) — the generation held now
 *   Changed (bool)      — files were stored (always true for an add)
 *   Files (int)         — files stored
 */
type RemoteSet struct {
	Name       string
	Source     string
	Manifest   string
	Generation uint64
	Changed    bool
	Files      int
}

/** SetFetchOptions sets the options of the fetcher a reference, an add, a
 * refresh and a search reach the web with. Redirects stay on the same origin
 * whatever is set. What is set replaces the pace a DB given nothing keeps, so
 * a program that talks to other people's sites sets Pause, Robots and
 * StrictRobots too.
 *
 * Parameters:
 *   o (fetch.Options) — the options
 *
 * Example:
 *   db.SetFetchOptions(fetch.Options{UserAgent: "cmarkfind/0.1", Pause: time.Second, Robots: true, StrictRobots: true})
 */
func (d *DB) SetFetchOptions(o fetch.Options) { d.client = pubindex.NewClient(o) }

/** SetClient sets the client that reaches published indexes, so that a caller
 * that has already asked a site for its index shares the pause and the one read
 * of robots.txt with what an add or refresh asks next. Each search is a run of
 * its own (remote.Client.Run) that shares the client's pace. Set it before the
 * DB is used from more than one goroutine.
 *
 * Parameters:
 *   c (*remote.Client) — the client
 *
 * Example:
 *   c := remote.NewClient(opts)
 *   found, _ := c.Discover(ctx, site)
 *   db.SetClient(c)
 */
func (d *DB) SetClient(c *pubindex.Client) { d.client = c }

// published is the client; when none was set, one that asks a site no faster
// than a second apart and heeds its robots.txt and its answers.
func (d *DB) published() *pubindex.Client {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.client == nil {
		d.client = pubindex.NewClient(fetch.Options{Pause: time.Second, Robots: true, StrictRobots: true})
	}
	return d.client
}

/** SetSource returns where a set's index comes from.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the query
 *   name (string)         — a set's name as Sets reports it
 *
 * Returns:
 *   string — "local", "mirror" or "reference"; empty when there is no such set
 *   error  — from the database
 *
 * Example:
 *   src, err := db.SetSource(ctx, "https://example.org/.well-known/toc.opml")
 */
func (d *DB) SetSource(ctx context.Context, name string) (string, error) {
	var src string
	err := d.sql.QueryRowContext(ctx, `SELECT source FROM sets WHERE site = ?`, name).Scan(&src)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return src, classify(err)
}

/** AddRemoteSet makes a set from a published index: a mirror (the files are
 * fetched, verified and stored) or a reference (the manifest is verified and
 * stored). Nothing is left behind when it fails.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the fetches
 *   name (string)         — the set's name; ErrSetExists when a set has it
 *   source (string)       — "mirror" or "reference"
 *   manifestURL (string)  — the address of the manifest.json
 *
 * Returns:
 *   *RemoteSet — what was stored
 *   error      — ErrSetExists; ErrIndexShared; the errors of pubindex.Mirror (index.IsDataError, index.IsMissing, fetch.ErrUnavailable); database errors
 *
 * Example:
 *   rs, err := db.AddRemoteSet(ctx, "https://example.org/.well-known/toc.opml", "mirror", "https://example.org/cmarkfind/manifest.json")
 */
func (d *DB) AddRemoteSet(ctx context.Context, name, source, manifestURL string) (*RemoteSet, error) {
	if source != "mirror" && source != "reference" {
		return nil, fmt.Errorf("an index set's source is mirror or reference, not %q", source)
	}
	var one int
	if err := d.sql.QueryRowContext(ctx, `SELECT 1 FROM sets WHERE site = ?`, name).Scan(&one); err == nil {
		return nil, fmt.Errorf("%w: %s", ErrSetExists, name)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, classify(err)
	}
	if err := d.claim(ctx); err != nil {
		return nil, err
	}
	dir := d.SetIndexDir(name)
	if err := os.RemoveAll(dir); err != nil { // a folder left by an earlier run: ours, and no set owns it
		return nil, fmt.Errorf("%w: %w", ErrIndex, err)
	}
	var rep *pubindex.Report
	var err error
	if source == "mirror" {
		rep, err = d.published().Mirror(ctx, manifestURL, dir)
	} else {
		rep, err = d.published().StoreManifest(ctx, manifestURL, dir)
	}
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	if err := writeSource(dir, sourceFile{Manifest: manifestURL, CheckedAt: stamp(), Generation: rep.Generation}); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	// the files are in place: a cancel that comes now is too late to leave them unrecorded
	if _, err := d.sql.ExecContext(context.WithoutCancel(ctx), `INSERT INTO sets(site, source, generation, added_at) VALUES (?, ?, ?, ?)`, name, source, rep.Generation, stamp()); err != nil {
		os.RemoveAll(dir)
		return nil, classify(err)
	}
	return &RemoteSet{Name: name, Source: source, Manifest: manifestURL, Generation: rep.Generation, Changed: true, Files: rep.Files}, nil
}

// writeSource writes source.json into dir, atomically.
func writeSource(dir string, sf sourceFile) error {
	b, _ := json.MarshalIndent(sf, "", "  ")
	tmp, err := os.CreateTemp(dir, ".source-")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrIndex, err)
	}
	_, werr := tmp.Write(append(b, '\n'))
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("%w: %w", ErrIndex, errors.Join(werr, cerr))
	}
	os.Chmod(tmp.Name(), 0o644)
	if err := os.Rename(tmp.Name(), filepath.Join(dir, "source.json")); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("%w: %w", ErrIndex, err)
	}
	return nil
}

// readSource reads source.json of a set's folder.
func readSource(dir string) (sourceFile, error) {
	var sf sourceFile
	b, err := os.ReadFile(filepath.Join(dir, "source.json"))
	if err != nil {
		return sf, err
	}
	if err := json.Unmarshal(b, &sf); err != nil || sf.Manifest == "" {
		return sf, fmt.Errorf("%w: source.json is not what this program writes", index.ErrData)
	}
	return sf, nil
}

// referenceReader makes the source of the reference whose manifest address and
// folder are given.
type referenceReader func(manifestURL, dir string) (index.Source, error)

// openRemoteSet opens the index of a mirror (from its folder) or a reference
// (its stored manifest, the rest as read makes it). A published index is never
// built here.
func (d *DB) openRemoteSet(site, source string, read referenceReader) (*index.Index, error) {
	dir := d.SetIndexDir(site)
	if source == "mirror" {
		ix, err := index.Open(dir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", site, err)
		}
		return ix, nil
	}
	sf, err := readSource(dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", site, err)
	}
	src, err := read(sf.Manifest, dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", site, err)
	}
	ix, err := index.OpenSource(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", site, err)
	}
	return ix, nil
}

// indexedPages is the number of pages in the indexes of the given sets: what
// searching them can reach. A set with no index counts none.
func (d *DB) indexedPages(sites []string) int {
	n := 0
	for _, s := range sites {
		if ix, err := index.Open(d.SetIndexDir(s)); err == nil {
			n += ix.Count()
		}
	}
	return n
}

// refuseRemoteSet is ErrRemoteSet when name is a mirror or reference: an act
// for a set built here (a fill, a field mapping) is not for it.
func (d *DB) refuseRemoteSet(ctx context.Context, name string) error {
	src, err := d.SetSource(ctx, name)
	if err != nil {
		return err
	}
	if src != "" && src != "local" {
		return fmt.Errorf("%w: %s is a %s", ErrRemoteSet, name, src)
	}
	return nil
}

// ErrNotPublished marks a set built here being asked to refresh: only a mirror
// or reference has a published index to check (exit class usage, 2).
var ErrNotPublished = errors.New("the index set is built here, not from a published index")

/** RemoteInfo is what is kept of where a mirror's or reference's index came from.
 *
 * Fields:
 *   Manifest (string)   — the address of its manifest.json
 *   CheckedAt (string)  — when the manifest was last read, RFC 3339 UTC
 *   Generation (uint64) — the generation held
 */
type RemoteInfo struct {
	Manifest   string
	CheckedAt  string
	Generation uint64
}

/** RemoteInfoOf reads source.json of a mirror or reference.
 *
 * Parameters:
 *   name (string) — a set's name as Sets reports it
 *
 * Returns:
 *   *RemoteInfo — nil for a set built here
 *   error       — ErrNoSet; a data error for a source.json that is not this program's
 *
 * Example:
 *   ri, err := db.RemoteInfoOf(ctx, name)
 */
func (d *DB) RemoteInfoOf(ctx context.Context, name string) (*RemoteInfo, error) {
	src, err := d.SetSource(ctx, name)
	if err != nil {
		return nil, err
	}
	if src == "" {
		return nil, fmt.Errorf("%w: %s", ErrNoSet, name)
	}
	if src == "local" {
		return nil, nil
	}
	sf, err := readSource(d.SetIndexDir(name))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return &RemoteInfo{Manifest: sf.Manifest, CheckedAt: sf.CheckedAt, Generation: sf.Generation}, nil
}

/** RefreshRemoteSet reads a mirror's or reference's manifest again and acts by
 * its generation: a higher one replaces what is held (a mirror fetches and
 * swaps every file, a reference stores the new manifest), an equal one changes
 * nothing and fetches no shard, a lower one is refused as a rollback and
 * changes nothing. There is no expiry: a set is as old as its last refresh.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the fetches
 *   name (string)         — a mirror or reference, as Sets reports its name
 *
 * Returns:
 *   *RemoteSet — Generation held now and whether files were stored
 *   error      — ErrNoSet; ErrNotPublished for a set built here; remote.ErrRollback (a data error), other data errors, a wrapped fetch.ErrUnavailable
 *
 * Example:
 *   rs, err := db.RefreshRemoteSet(ctx, name)
 */
func (d *DB) RefreshRemoteSet(ctx context.Context, name string) (*RemoteSet, error) {
	return d.fetchAgain(ctx, name, false)
}

/** ReplaceRemoteSet makes a mirror or reference anew from its manifest address,
 * whatever generation is published. What the held copy has and matches its
 * digest is not fetched again, and the held copy stays until the new one is
 * whole.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the fetches
 *   name (string)         — a mirror or reference, as Sets reports its name
 *
 * Returns:
 *   *RemoteSet — what is held now; Files counts the files fetched
 *   error      — as RefreshRemoteSet, but never remote.ErrRollback
 *
 * Example:
 *   rs, err := db.ReplaceRemoteSet(ctx, name)
 */
func (d *DB) ReplaceRemoteSet(ctx context.Context, name string) (*RemoteSet, error) {
	return d.fetchAgain(ctx, name, true)
}

// fetchAgain is RefreshRemoteSet, or with again ReplaceRemoteSet.
func (d *DB) fetchAgain(ctx context.Context, name string, again bool) (*RemoteSet, error) {
	src, err := d.SetSource(ctx, name)
	if err != nil {
		return nil, err
	}
	switch src {
	case "":
		return nil, fmt.Errorf("%w: %s", ErrNoSet, name)
	case "local":
		return nil, fmt.Errorf("%w: %s", ErrNotPublished, name)
	}
	if err := d.claim(ctx); err != nil {
		return nil, err
	}
	dir := d.SetIndexDir(name)
	sf, err := readSource(dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	c := d.published()
	reach := c.Mirror
	switch {
	case src == "mirror" && again:
		reach = c.MirrorAgain
	case src != "mirror" && again:
		reach = c.StoreManifestAgain
	case src != "mirror":
		reach = c.StoreManifest
	}
	rep, err := reach(ctx, sf.Manifest, dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	// a swapped mirror folder holds the published files only; source.json is written again
	if err := writeSource(dir, sourceFile{Manifest: sf.Manifest, CheckedAt: stamp(), Generation: rep.Generation}); err != nil {
		return nil, err
	}
	if _, err := d.sql.ExecContext(context.WithoutCancel(ctx), `UPDATE sets SET generation = ? WHERE site = ?`, rep.Generation, name); err != nil {
		return nil, classify(err)
	}
	return &RemoteSet{Name: name, Source: src, Manifest: sf.Manifest, Generation: rep.Generation, Changed: rep.Changed, Files: rep.Files}, nil
}
