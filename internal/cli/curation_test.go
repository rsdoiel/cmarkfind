package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func searchCode(t *testing.T, db, q string) int { return do(t, "-db", db, "search", q).code }

func TestForgetBySiteLeavesTheOtherSiteAndKeepsWhatWasFilledByTheSameName(t *testing.T) {
	db := dbPath(t)
	one, srv := localSite(t), webSite(t)
	do(t, "-db", db, "indexer", "build", one)
	do(t, "-db", db, "indexer", "build", "-pause", "0s", srv.URL)
	r := do(t, "-db", db, "indexer", "delete", one)
	if r.code != 0 || !strings.Contains(r.out, "deleted 3") {
		t.Fatalf("%+v", r)
	}
	if searchCode(t, db, "otter") != 1 {
		t.Error("forgotten pages are still found")
	}
	if searchCode(t, db, "badgers") != 0 {
		t.Error("the other site was touched")
	}
	// the address form: the root and the outline name the same site
	r = do(t, "-db", db, "indexer", "delete", srv.URL)
	if r.code != 0 || !strings.Contains(r.out, "deleted 3") {
		t.Errorf("by root address: %+v", r)
	}
}

func TestForgetDryRunDeletesNothingAndAllEmptiesTheCorpus(t *testing.T) {
	db := filled(t)
	r := do(t, "-db", db, "indexer", "delete", "-dry-run", "-all")
	if r.code != 0 || !strings.Contains(r.out, "would delete 3") {
		t.Fatalf("%+v", r)
	}
	if searchCode(t, db, "badgers") != 0 {
		t.Fatal("dry run deleted")
	}
	r = do(t, "-db", db, "indexer", "delete", "-all", "-json")
	if j := parseJSON(t, r.out); r.code != 0 || j["forgotten"] != float64(3) {
		t.Errorf("%+v", r)
	}
	if st := parseJSON(t, do(t, "-db", db, "list", "-json").out); len(st["sets"].([]any)) != 0 {
		t.Errorf("list %v", st)
	}
}

func TestCurationExitCodes(t *testing.T) {
	db := filled(t)
	missing := filepath.Join(t.TempDir(), "none.db")
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"forget nothing named", []string{"-db", db, "indexer", "delete"}, 2},
		{"forget a site and -all", []string{"-db", db, "indexer", "delete", "-all", "x"}, 2},
		{"forget two sites", []string{"-db", db, "indexer", "delete", "a", "b"}, 2},
		{"forget a site that stored nothing", []string{"-db", db, "indexer", "delete", t.TempDir()}, 1},
		{"forget missing corpus", []string{"-db", missing, "indexer", "delete", "-all"}, 66},
		{"help indexer-delete", []string{"help", "indexer-delete"}, 0},
	}
	for _, c := range cases {
		if r := do(t, c.args...); r.code != c.want {
			t.Errorf("%s: exit %d, want %d\nstdout %q\nstderr %q", c.name, r.code, c.want, r.out, r.errOut)
		}
	}
}

func TestAVersion1CorpusIsUpgradedByTheNextCommand(t *testing.T) {
	db := filled(t)
	raw, err := openRaw(db)
	if err != nil {
		t.Fatal(err)
	}
	raw.Exec(`UPDATE meta SET value = '1' WHERE key = 'schema_version'`)
	raw.Close()
	if r := do(t, "-db", db, "search", "badgers"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(db); err != nil || searchCode(t, db, "badgers") != 0 {
		t.Error("pages lost")
	}
}
