package corpus

import (
	"context"
	"sort"
	"strings"
)

/** SiteStat counts the pages that came from one site by one tier.
 *
 * Fields:
 *   Site (string) — the outline address or local root they were filled from
 *   Tier (string) — how they entered the corpus
 *   Pages (int)   — pages in the indexes
 *
 * Example:
 *   fmt.Println(s.Site, s.Tier, s.Pages)
 */
type SiteStat struct {
	Site, Tier string
	Pages      int
}

/** Stats says what a corpus holds.
 *
 * Fields:
 *   Pages (int)         — pages in the indexes
 *   SchemaVersion (int) — the schema the file carries
 *   Sites ([]SiteStat)  — counts by site and tier, ordered by site then tier
 *   DocumentOnly ([]string) — very common words the index holds without positions
 *   NotIndexed ([]string)   — addresses the last index build left out because a
 *                             page's text is over one index file's limit; they are
 *                             not searchable
 *
 * Example:
 *   fmt.Printf("%d pages\n", st.Pages)
 */
type Stats struct {
	Pages         int
	SchemaVersion int
	Sites         []SiteStat
	DocumentOnly  []string // words the index holds without positions
	NotIndexed    []string // pages the last index build left out: too big for an index file
}

/** Stats counts what the corpus holds.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the query
 *
 * Returns:
 *   *Stats — the counts; zero for an empty corpus
 *   error  — from the database
 *
 * Example:
 *   st, err := db.Stats(ctx)
 */
func (d *DB) Stats(ctx context.Context) (*Stats, error) {
	st := &Stats{SchemaVersion: SchemaVersion}
	srows, err := d.sql.QueryContext(ctx, `SELECT document_only, not_indexed FROM sets`)
	if err != nil {
		return nil, classify(err)
	}
	only, skipped := map[string]bool{}, map[string]bool{}
	for srows.Next() {
		var o, n string
		if err := srows.Scan(&o, &n); err != nil {
			srows.Close()
			return nil, classify(err)
		}
		for _, w := range strings.Split(o, "\n") {
			if w != "" {
				only[w] = true
			}
		}
		for _, a := range strings.Split(n, "\n") {
			if a != "" {
				skipped[a] = true
			}
		}
	}
	srows.Close()
	for w := range only {
		st.DocumentOnly = append(st.DocumentOnly, w)
	}
	sort.Strings(st.DocumentOnly)
	for a := range skipped {
		st.NotIndexed = append(st.NotIndexed, a)
	}
	sort.Strings(st.NotIndexed)
	sets, err := d.Sets(ctx)
	if err != nil {
		return nil, err
	}
	for _, x := range sets {
		if x.Source != "local" {
			continue
		}
		st.Pages += x.Pages
		st.Sites = append(st.Sites, SiteStat{Site: x.Name, Tier: tierOf(x.Name), Pages: x.Pages})
	}
	return st, nil
}
