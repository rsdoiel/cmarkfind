package remote

// Files that are not fetched twice: what a failed run had verified, what the
// held copy already has, and the manifest a Discover has just read.

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/rsdoiel/cmarkfind/index"
)

/** PartialDir is the folder beside a mirror's folder where a download that did
 * not finish keeps the files that matched their digests, for the next one.
 *
 * Parameters:
 *   dir (string) — the mirror's folder
 *
 * Returns:
 *   string — the folder; it is there only after such a download
 *
 * Example:
 *   os.RemoveAll(remote.PartialDir(dir)) // forget what was kept
 */
func PartialDir(dir string) string {
	dir = filepath.Clean(dir)
	return filepath.Join(filepath.Dir(dir), "."+filepath.Base(dir)+".partial")
}

/** MirrorAgain makes the mirror of the index at manifestURL anew: as Mirror,
 * but whatever generation is held, a lower or an equal one too. Files the held
 * copy or an unfinished download has are taken from there when they match their
 * digests. The held copy stays until the new one is whole.
 *
 * Parameters:
 *   ctx (context.Context)  — cancels the requests
 *   manifestURL (string)   — an http or https address ending in /manifest.json
 *   dir (string)           — the mirror's folder
 *
 * Returns:
 *   *Report — as Mirror; Changed is true
 *   error   — as Client.Mirror, but never ErrRollback
 *
 * Example:
 *   rep, err := c.MirrorAgain(ctx, manifestURL, "idx/example")
 */
func (c *Client) MirrorAgain(ctx context.Context, manifestURL, dir string) (*Report, error) {
	src, err := c.source(ctx, manifestURL)
	if err != nil {
		return nil, err
	}
	return c.mirror(ctx, src, manifestURL, dir, true)
}

/** StoreManifestAgain is StoreManifest whatever generation is stored.
 *
 * Parameters:
 *   ctx (context.Context)  — cancels the request
 *   manifestURL (string)   — an http or https address ending in /manifest.json
 *   dir (string)           — the reference's folder
 *
 * Returns:
 *   *Report — as StoreManifest; Changed is true
 *   error   — as Client.StoreManifest, but never ErrRollback; the stored manifest stays
 *
 * Example:
 *   rep, err := c.StoreManifestAgain(ctx, manifestURL, "idx/example")
 */
func (c *Client) StoreManifestAgain(ctx context.Context, manifestURL, dir string) (*Report, error) {
	src, err := c.source(ctx, manifestURL)
	if err != nil {
		return nil, err
	}
	return storeManifest(src, manifestURL, dir, true)
}

// remember keeps the manifest a discovery has read, for the one download or
// reference that follows it.
func (c *Client) remember(href string, b []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.manifests == nil {
		c.manifests = map[string][]byte{}
	}
	c.manifests[href] = b
}

// recall gives the remembered manifest once.
func (c *Client) recall(href string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.manifests[href]
	delete(c.manifests, href)
	return b, ok
}

// onDisk reads name from the first of dirs that holds it whole.
func onDisk(name string, dirs ...string) ([]byte, string) {
	if !fs.ValidPath(name) || !fileName.MatchString(name) || name == "manifest.json" {
		return nil, ""
	}
	for _, d := range dirs {
		if b, err := os.ReadFile(filepath.Join(d, filepath.FromSlash(name))); err == nil && index.NamedBy(name, b) {
			return b, d
		}
	}
	return nil, ""
}

// prune removes from dir every file that is not in keep.
func prune(dir string, keep map[string][]byte) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if _, ok := keep[filepath.ToSlash(rel)]; !ok {
			return os.Remove(p)
		}
		return nil
	})
}

// onlyManifest reports whether an unfinished download holds nothing to reuse.
func onlyManifest(stage string) bool {
	only := true
	filepath.WalkDir(stage, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() != "manifest.json" {
			only = false
			return fs.SkipAll
		}
		return nil
	})
	return only
}

// discard removes an unfinished download that holds no file worth keeping.
func discard(stage string) {
	if onlyManifest(stage) {
		os.RemoveAll(stage)
	}
}

// keepFile puts a file of a reference in its folder, whole or not at all. A
// failure is not reported: the file is fetched again when it is wanted. The
// folder itself is never made, so a set deleted during a search stays deleted.
func keepFile(dir, name string, b []byte) {
	dst := filepath.Join(dir, filepath.FromSlash(name))
	os.Mkdir(filepath.Dir(dst), 0o755)
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".keep-")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name()) // nothing to remove once it is renamed
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr == nil && cerr == nil && os.Chmod(tmp.Name(), 0o644) == nil {
		os.Rename(tmp.Name(), dst)
	}
}

// drop removes the kept files the stored manifest does not name. Which page-text
// files it names is known only from its document tables, so nothing is removed
// until all of them are kept; and nothing when the stored manifest is no longer
// the one this Reference read.
func (r *Reference) drop() {
	held, err := os.ReadFile(filepath.Join(r.dir, "manifest.json"))
	if err != nil || !bytes.Equal(held, r.manifest) {
		return
	}
	ix, err := index.OpenSource(os.DirFS(r.dir)) // the kept files alone: no request
	if err != nil {
		return
	}
	names, err := ix.FileNames()
	if err != nil {
		return // a document table is not here yet
	}
	named := make(map[string]bool, len(names))
	for _, n := range names {
		named[n] = true
	}
	for _, kind := range []string{"w", "d", "x", "f"} {
		ents, err := os.ReadDir(filepath.Join(r.dir, kind))
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !named[kind+"/"+e.Name()] {
				os.Remove(filepath.Join(r.dir, kind, e.Name()))
			}
		}
	}
}

/** ErrNotKept says a file of a referenced index is wanted that is not kept, from
 * a Source that fetches nothing.
 */
var ErrNotKept = errors.New("a file of the index is not kept")

/** Kept is a reference read from its folder alone, for a search that must not
 * wait: it asks no site for anything.
 */
type Kept struct {
	dir    string
	missed atomic.Bool
}

/** NewKept makes the Source of a reference that reads only what its folder
 * holds: the stored manifest, and the files searches have kept that match their
 * digests.
 *
 * Parameters:
 *   dir (string) — the reference's folder
 *
 * Returns:
 *   *Kept — an index.Source; a file that is not kept is ErrNotKept
 *
 * Example:
 *   ix, err := index.OpenSource(remote.NewKept(dir))
 */
func NewKept(dir string) *Kept { return &Kept{dir: dir} }

/** Open is fs.FS.
 *
 * Parameters:
 *   name (string) — "manifest.json" or "kind/digest.cbor[.gz]"
 *
 * Returns:
 *   fs.File — the file's bytes
 *   error   — fs.ErrNotExist without a manifest; fs.ErrInvalid for another name; ErrNotKept for a file that is not kept or is damaged
 *
 * Example:
 *   f, err := k.Open("manifest.json")
 */
func (k *Kept) Open(name string) (fs.File, error) {
	var b []byte
	switch {
	case name == "manifest.json":
		var err error
		if b, err = os.ReadFile(filepath.Join(k.dir, name)); err != nil {
			return nil, err
		}
	case !fs.ValidPath(name) || !fileName.MatchString(name):
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	default:
		if b, _ = onDisk(name, k.dir); b == nil {
			k.missed.Store(true)
			return nil, ErrNotKept
		}
	}
	return &file{name: name, r: bytes.NewReader(b), size: int64(len(b))}, nil
}

/** Missed reports whether a file was wanted that is not kept, so that what was
 * read from this Source is not the whole of what was asked.
 *
 * Returns:
 *   bool — true once any Open has answered ErrNotKept
 *
 * Example:
 *   if k.Missed() { leaveOut(site) }
 */
func (k *Kept) Missed() bool { return k.missed.Load() }
