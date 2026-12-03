package corpus

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	pubindex "github.com/rsdoiel/cmarkfind/remote"
)

/** Forget deletes one index set: its row and its index folder. A collection's
 * folder record goes with it.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the delete
 *   site (string)         — the set's name (an outline address, an absolute folder or a collection)
 *
 * Returns:
 *   int   — pages the set's index held; 0 when there was no such set
 *   error — from the database
 *
 * Example:
 *   n, err := db.Forget(ctx, "https://example.org/.well-known/toc.opml")
 */
func (d *DB) Forget(ctx context.Context, site string) (int, error) {
	n, err := d.CountSite(ctx, site)
	if err != nil {
		return 0, err
	}
	if err := d.dropSets(ctx, []string{site}); err != nil {
		return 0, err
	}
	if _, err := d.sql.ExecContext(ctx, `DELETE FROM collections WHERE name = ?`, site); err != nil {
		return 0, classify(err)
	}
	return n, nil
}

/** Unfinished reports whether a download of the index set named site was left
 * unfinished: the folder that holds its verified files is there. Forget removes
 * it. It changes nothing.
 *
 * Parameters:
 *   site (string) — the set's name, whether or not there is such a set
 *
 * Returns:
 *   bool  — there is an unfinished download
 *   error — from the file system
 *
 * Example:
 *   left, err := db.Unfinished("https://example.org/.well-known/toc.opml")
 */
func (d *DB) Unfinished(site string) (bool, error) {
	_, err := os.Stat(pubindex.PartialDir(d.SetIndexDir(site)))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrIndex, err)
	}
	return true, nil
}

/** ForgetAll deletes every index set and every collection record.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the delete
 *
 * Returns:
 *   int   — pages the indexes held
 *   error — from the database
 *
 * Example:
 *   n, err := db.ForgetAll(ctx)
 */
func (d *DB) ForgetAll(ctx context.Context) (int, error) {
	sets, err := d.Sets(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	names := make([]string, len(sets))
	for i, s := range sets {
		n += s.Pages
		names[i] = s.Name
	}
	if err := d.dropSets(ctx, names); err != nil {
		return 0, err
	}
	if _, err := d.sql.ExecContext(ctx, `DELETE FROM collections`); err != nil {
		return 0, classify(err)
	}
	return n, nil
}

/** CountSite counts the pages an index set holds: what Forget would delete. It
 * changes nothing.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the query
 *   site (string)         — the set's name
 *
 * Returns:
 *   int   — the count; 0 for a set that is not there or has no index
 *   error — from the database
 *
 * Example:
 *   n, err := db.CountSite(ctx, site)
 */
func (d *DB) CountSite(ctx context.Context, site string) (int, error) {
	return d.indexedPages([]string{site}), nil
}
