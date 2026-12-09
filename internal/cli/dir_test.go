package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Issue 13: -dir, CMARKFIND_DIR and a .cmarkfind directory in the working
// directory, through the real verbs.

func inWorkspace(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
	for _, v := range []string{"CMARKFIND_DB", "CMARKFIND_DIR", "CMARKFIND_INDEX"} {
		t.Setenv(v, "")
	}
	t.Setenv("XDG_DATA_HOME", filepath.Join(d, "xdg"))
	return d
}

func TestDirHoldsTheIndexFileAndTheIndexesAndBuildCreatesIt(t *testing.T) {
	ws := inWorkspace(t)
	dir := filepath.Join(ws, "store")
	if r := do(t, "-dir", dir, "indexer", "build", localSite(t)); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, p := range []string{"corpus.db", "index"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Errorf("-dir %s lacks %s: %v", dir, p, err)
		}
	}
	if r := do(t, "-dir", dir, "search", "otter"); r.code != 0 || !strings.Contains(r.out, "Otters") {
		t.Errorf("search in -dir: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(ws, "xdg")); err == nil {
		t.Error("the user data directory was touched")
	}
}

func TestSearchOfAMissingDirIsNoIndexSetsAndCreatesNothing(t *testing.T) {
	ws := inWorkspace(t)
	r := do(t, "-dir", filepath.Join(ws, "nothing"), "search", "otter")
	if r.code != 66 {
		t.Errorf("exit %d, want 66\n%+v", r.code, r)
	}
	if _, err := os.Stat(filepath.Join(ws, "nothing")); err == nil {
		t.Error("search made the directory")
	}
}

func TestTheEnvironmentDirAndTheWorkingDirectoryStoreAreFound(t *testing.T) {
	ws := inWorkspace(t)
	env := filepath.Join(ws, "envdir")
	t.Setenv("CMARKFIND_DIR", env)
	if r := do(t, "indexer", "build", localSite(t)); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(filepath.Join(env, "corpus.db")); err != nil {
		t.Errorf("CMARKFIND_DIR not used: %v", err)
	}
	t.Setenv("CMARKFIND_DIR", "")
	// nothing is found in the working directory until .cmarkfind exists
	if r := do(t, "search", "otter"); r.code != 66 {
		t.Errorf("no .cmarkfind yet: exit %d, want 66", r.code)
	}
	os.Mkdir(filepath.Join(ws, ".cmarkfind"), 0o755)
	if r := do(t, "indexer", "build", localSite(t)); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(filepath.Join(ws, ".cmarkfind", "corpus.db")); err != nil {
		t.Errorf("./.cmarkfind not used: %v", err)
	}
	if r := do(t, "search", "otter"); r.code != 0 || !strings.Contains(r.out, "Otters") {
		t.Errorf("search in ./.cmarkfind: %+v", r)
	}
}

func TestDbBeatsDirAndDirTakesAValueWithAnEquals(t *testing.T) {
	ws := inWorkspace(t)
	db := filepath.Join(ws, "named.db")
	if r := do(t, "-dir="+filepath.Join(ws, "d"), "-db", db, "indexer", "build", localSite(t)); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(db); err != nil {
		t.Errorf("-db not used: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ws, "d")); err == nil {
		t.Error("-dir was used as well")
	}
	if r := do(t, "-dir"); r.code != 2 {
		t.Errorf("-dir with no value: exit %d, want 2", r.code)
	}
}

func TestServerShowSaysWhichIndexFileItReadsAndWhy(t *testing.T) {
	ws := inWorkspace(t)
	dir := filepath.Join(ws, "store")
	do(t, "-dir", dir, "indexer", "build", localSite(t))
	r := do(t, "-dir", dir, "server", "show")
	if want := "index file " + filepath.Join(dir, "corpus.db") + " (from -dir)"; !strings.Contains(r.out, want) {
		t.Errorf("show lacks %q:\n%s", want, r.out)
	}
	j := parseJSON(t, do(t, "-dir", dir, "server", "show", "-json").out)
	f, _ := j["index_file"].(map[string]any)
	if f["path"] != filepath.Join(dir, "corpus.db") || f["from"] != "-dir" {
		t.Errorf("index_file in JSON: %v", j["index_file"])
	}
}
