package corpus

import (
	"context"
	"testing"
)

// A page marked gone must not reach an index.
func TestIndexPagesSkipGone(t *testing.T) {
	db, _ := open(t)
	twoSites(t, db)
	ctx := context.Background()
	pages, err := db.IndexPages(ctx)
	if err != nil || len(pages) != 3 {
		t.Fatalf("got %d pages, %v", len(pages), err)
	}
	if _, err := db.sql.Exec(`UPDATE pages SET gone_at = 'x' WHERE address LIKE '%a.md'`); err != nil {
		t.Fatal(err)
	}
	pages, err = db.IndexPages(ctx)
	if err != nil || len(pages) != 2 {
		t.Fatalf("got %d pages, %v: %+v", len(pages), err, pages)
	}
	p := pages[0]
	if p.Address == "" || p.Title == "" || p.Body == "" {
		t.Errorf("page not filled: %+v", p)
	}
}
