package remote

// Files that are not fetched twice: what a failed run had verified, what the
// held copy already has, and the manifest a Discover has just read.

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"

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
