package corpus

import (
	"context"
	"os"

	"github.com/rsdoiel/markdownweb/toc"
)

// setBuildCounts is what the old BuildSets reported.
type setBuildCounts struct{ Built, Unchanged int }

// rebuildAll reads every folder-built set from its folder again, as a second
// `indexer build` does (a corpus keeps no pages to rebuild from), and says how
// many sets got a new index generation.
func rebuildAll(ctx context.Context, db *DB) (*setBuildCounts, error) {
	before := map[string]int{}
	rows, err := db.sql.QueryContext(ctx, `SELECT site, generation FROM sets WHERE source = 'local'`)
	if err != nil {
		return nil, err
	}
	var sites []string
	for rows.Next() {
		var s string
		var g int
		rows.Scan(&s, &g)
		before[s] = g
		sites = append(sites, s)
	}
	rows.Close()
	out := &setBuildCounts{}
	for _, s := range sites {
		if st, err := os.Stat(s); err != nil || !st.IsDir() {
			continue
		}
		var root string
		if db.sql.QueryRowContext(ctx, `SELECT root FROM collections WHERE name = ?`, s).Scan(&root) == nil {
			continue
		}
		if _, err := db.FillLocal(ctx, s, toc.Limits{}); err != nil {
			return out, err
		}
	}
	for _, s := range sites {
		var g int
		if db.sql.QueryRowContext(ctx, `SELECT generation FROM sets WHERE site = ?`, s).Scan(&g) == nil && g != before[s] {
			out.Built++
		} else {
			out.Unchanged++
		}
	}
	return out, nil
}
