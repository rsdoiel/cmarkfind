package corpus

import "context"

/** Forget deletes the pages stored from one site, with their index entries.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the delete
 *   site (string)         — the site as stored (an outline address or an absolute folder)
 *
 * Returns:
 *   int   — pages deleted; 0 when the site stored nothing
 *   error — from the database
 *
 * Example:
 *   n, err := db.Forget(ctx, "https://example.org/.well-known/toc.opml")
 */
func (d *DB) Forget(ctx context.Context, site string) (int, error) {
	if src, err := d.SetSource(ctx, site); err != nil {
		return 0, err
	} else if src != "" && src != "local" { // a mirror or reference holds no pages: it goes with its folder, and says how many pages it held
		n, _ := d.publishedPages(ctx, []string{site})
		return n, d.dropSets(ctx, []string{site})
	}
	n, err := d.forget(ctx, site)
	if err == nil {
		err = d.dropSets(ctx, []string{site})
	}
	return n, err
}

func (d *DB) forget(ctx context.Context, site string) (int, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return 0, classify(err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM pages WHERE site = ?`, site)
	n, err := affected(res, err)
	if err != nil {
		return 0, err
	}
	for _, q := range []string{`DELETE FROM attempts WHERE site = ?`, `DELETE FROM sites WHERE site = ?`, `DELETE FROM collections WHERE name = ?`} {
		if _, err := tx.ExecContext(ctx, q, site); err != nil {
			return 0, classify(err)
		}
	}
	return n, classify(tx.Commit())
}

/** ForgetAll deletes every page. 
 *
 * Parameters:
 *   ctx (context.Context) — cancels the delete
 *
 * Returns:
 *   int   — pages deleted
 *   error — from the database
 *
 * Example:
 *   n, err := db.ForgetAll(ctx)
 */
func (d *DB) ForgetAll(ctx context.Context) (int, error) {
	n, err := d.forgetAll(ctx)
	if err == nil {
		err = d.ensureSets(ctx) // no page is left, so no set is
	}
	return n, err
}

func (d *DB) forgetAll(ctx context.Context) (int, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return 0, classify(err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM pages`)
	n, err := affected(res, err)
	if err != nil {
		return 0, err
	}
	for _, q := range []string{`DELETE FROM attempts`, `DELETE FROM sites`, `DELETE FROM collections`} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return 0, classify(err)
		}
	}
	return n, classify(tx.Commit())
}

/** CountSite counts the pages stored from a site, gone pages included: what
 * Forget would delete. It changes nothing.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the query
 *   site (string)         — the site as stored
 *
 * Returns:
 *   int   — the count
 *   error — from the database
 *
 * Example:
 *   n, err := db.CountSite(ctx, site)
 */
func (d *DB) CountSite(ctx context.Context, site string) (int, error) {
	var n int
	err := d.sql.QueryRowContext(ctx, `SELECT count(*) FROM pages WHERE site = ?`, site).Scan(&n)
	return n, classify(err)
}
