package corpus

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// tierOf is the tier of the hits of a built set: a site on the web is read
// through its table of contents ("toc"), anything else is the person's own.
func tierOf(site string) string {
	if strings.HasPrefix(site, "http://") || strings.HasPrefix(site, "https://") {
		return "toc"
	}
	return "own"
}

// pageToken is what a page contributes to a set's state: its address, the hash
// of its text and a short hash of its front matter. Two builds with equal
// tokens for a page read the same page.
func pageToken(p setPage) string {
	m := sha256.Sum256([]byte(p.meta))
	return fmt.Sprintf("%s %s %x", p.address, p.hash, m[:6])
}

// stateOf is the lines of a set's page tokens, in address order.
func stateOf(pages []setPage) (string, map[string]string) {
	lines := make([]string, len(pages))
	by := make(map[string]string, len(pages))
	for i, p := range pages {
		t := pageToken(p)
		lines[i] = t
		by[p.address] = t
	}
	return strings.Join(lines, "\n"), by
}

func parseState(s string) map[string]string {
	by := map[string]string{}
	for _, l := range strings.Split(s, "\n") {
		if l == "" {
			continue
		}
		addr, _, _ := strings.Cut(l, " ")
		by[addr] = l
	}
	return by
}

// replaceSet makes the documents just read the set site: the set's index is
// written from them and the page counts in rep say what changed since the last
// build. The documents are not kept. A cancelled run leaves the set, its index
// and its counts as they were; so does a run with a failed page when keepOnFail
// is true (a page that could not be fetched may be there next time, and a
// partial index would lose it). With keepOnFail false the failed pages are left
// out of the new index (a file on disk that cannot be read now cannot be read
// by the next run either). A run that read no page at all removes the set.
func (d *DB) replaceSet(ctx context.Context, site string, pages []setPage, rep *FillReport, keepOnFail bool) error {
	if (keepOnFail && rep.Failed > 0) || ctx.Err() != nil {
		return nil
	}
	if err := d.claim(ctx); err != nil {
		return err
	}
	var oldState string
	err := d.sql.QueryRowContext(ctx, `SELECT page_state FROM sets WHERE site = ?`, site).Scan(&oldState)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return classify(err)
	}
	old := parseState(oldState)
	sort.Slice(pages, func(i, j int) bool { return pages[i].address < pages[j].address })
	state, now := stateOf(pages)
	rep.Added, rep.Updated, rep.Unchanged, rep.Gone = 0, 0, 0, 0
	for a, t := range now {
		switch o, ok := old[a]; {
		case !ok:
			rep.Added++
		case o != t:
			rep.Updated++
		default:
			rep.Unchanged++
		}
	}
	for a := range old {
		if _, ok := now[a]; !ok {
			rep.Gone++
		}
	}
	if len(pages) == 0 {
		if exists {
			return d.dropSets(ctx, []string{site})
		}
		return nil
	}
	if !exists {
		if _, err := d.sql.ExecContext(ctx, `INSERT INTO sets(site, source, added_at) VALUES (?, 'local', ?)`, site, stamp()); err != nil {
			return classify(err)
		}
	}
	if _, _, err := d.buildSet(ctx, site, pages); err != nil {
		return err
	}
	if _, err := d.sql.ExecContext(ctx, `UPDATE sets SET page_state = ? WHERE site = ?`, state, site); err != nil {
		return classify(err)
	}
	return nil
}
