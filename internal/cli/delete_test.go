package cli

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// indexer delete takes the name list shows, and removes what a first download
// that did not finish left behind.

func TestDeleteTakesTheManifestAddressASetIsNamedBy(t *testing.T) {
	s := publish(t, buildPublished(t, 1))
	db := newDB(t)
	name := s.URL + "/cmarkfind/manifest.json"
	if r := do(t, "-db", db, "indexer", "download", name); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := do(t, "-db", db, "indexer", "delete", name); r.code != 0 || r.out != "deleted 3 pages\n" {
		t.Errorf("%+v", r)
	}
	if r := do(t, "-db", db, "list"); strings.Contains(r.out, name) {
		t.Errorf("still listed: %s", r.out)
	}
}

// unfinished is a corpus whose first download of the address of(s) failed after
// some files, and the folders left behind.
func unfinished(t *testing.T, of func(*site) string) (addr, db string, left func() []string) {
	t.Helper()
	s := publish(t, buildPublished(t, 1))
	next := s.Config.Handler
	s.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/f/") {
			w.WriteHeader(500)
			return
		}
		next.ServeHTTP(w, r)
	})
	db = newDB(t)
	index := filepath.Join(t.TempDir(), "ix")
	t.Setenv("CMARKFIND_INDEX", index)
	addr = of(s)
	if r := do(t, "-db", db, "indexer", "download", addr); r.code != 69 {
		t.Fatalf("%+v", r)
	}
	left = func() []string {
		m, err := filepath.Glob(filepath.Join(index, "sets", ".*.partial"))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	if len(left()) != 1 {
		t.Fatalf("left %q", left())
	}
	return addr, db, left
}

func TestDeleteRemovesAnUnfinishedFirstDownloadAndSaysSo(t *testing.T) {
	for name, of := range map[string]func(*site) string{
		"by site":     func(s *site) string { return s.root() },
		"by manifest": func(s *site) string { return s.URL + "/cmarkfind/manifest.json" },
	} {
		t.Run(name, func(t *testing.T) {
			addr, db, left := unfinished(t, of)
			r := do(t, "-db", db, "indexer", "delete", "-dry-run", addr)
			if r.code != 0 || r.out != "would remove an unfinished download\n" || r.errOut != "" || len(left()) != 1 {
				t.Errorf("dry run: %+v, left %q", r, left())
			}
			r = do(t, "-db", db, "-json", "indexer", "delete", "-dry-run", addr)
			if r.code != 0 || r.out != `{"deleted":0,"dry_run":true,"unfinished":true}`+"\n" {
				t.Errorf("json: %+v", r)
			}
			r = do(t, "-db", db, "indexer", "delete", addr)
			if r.code != 0 || r.out != "removed an unfinished download\n" || r.errOut != "" || len(left()) != 0 {
				t.Errorf("delete: %+v, left %q", r, left())
			}
			if r = do(t, "-db", db, "indexer", "delete", addr); r.code != 1 {
				t.Errorf("a second delete: %+v", r)
			}
		})
	}
}
