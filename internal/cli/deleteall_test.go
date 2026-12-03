package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// indexer delete -all removes the unfinished downloads that belong to no index
// set, and says how many.

func TestDeleteAllRemovesUnfinishedDownloadsAndSaysHowMany(t *testing.T) {
	_, db, left := unfinished(t, func(s *site) string { return s.root() })
	r := do(t, "-db", db, "indexer", "delete", "-all", "-dry-run")
	if r.code != 0 || r.out != "would delete 0 pages\nwould remove 1 unfinished download\n" || len(left()) != 1 {
		t.Errorf("dry run: %+v, left %q", r, left())
	}
	r = do(t, "-db", db, "-json", "indexer", "delete", "-all", "-dry-run")
	if r.code != 0 || r.out != `{"deleted":0,"dry_run":true,"unfinished_downloads":1}`+"\n" {
		t.Errorf("json: %+v", r)
	}
	r = do(t, "-db", db, "indexer", "delete", "-all")
	if r.code != 0 || r.out != "deleted 0 pages\nremoved 1 unfinished download\n" || len(left()) != 0 {
		t.Errorf("delete: %+v, left %q", r, left())
	}
	r = do(t, "-db", db, "indexer", "delete", "-all")
	if r.code != 0 || r.out != "deleted 0 pages\n" {
		t.Errorf("a second delete: %+v", r)
	}
}

func TestDeleteAllLeavesOtherFoldersInTheIndexFolder(t *testing.T) {
	_, db, left := unfinished(t, func(s *site) string { return s.root() })
	sets := filepath.Dir(left()[0])
	others := []string{filepath.Join(sets, ".mine.partial"), filepath.Join(sets, "notes")}
	for _, d := range others {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if r := do(t, "-db", db, "indexer", "delete", "-all"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, d := range others {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("%s: %v", d, err)
		}
	}
}

func TestDeleteAllLeavesTheDownloadsInAFolderAnotherIndexFileOwns(t *testing.T) {
	_, _, left := unfinished(t, func(s *site) string { return s.root() })
	held := left()
	ix := os.Getenv("CMARKFIND_INDEX")
	other := newDB(t) // clears CMARKFIND_INDEX, so set it again
	t.Setenv("CMARKFIND_INDEX", ix)
	createCorpus(t, other)
	r := do(t, "-db", other, "indexer", "delete", "-all")
	if r.code != 0 || r.out != "deleted 0 pages\n" {
		t.Errorf("%+v", r)
	}
	if _, err := os.Stat(held[0]); err != nil {
		t.Errorf("another index file's download was removed: %v", err)
	}
}
