package corpus_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rsdoiel/cmarkfind/corpus"
)

// Issue 13: one directory holds the index file and the indexes. Order, first
// wins: -db, -dir, CMARKFIND_DB, CMARKFIND_DIR, ./.cmarkfind (when it exists),
// the user data directory.

func inCwd(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
	t.Setenv("CMARKFIND_DB", "")
	t.Setenv("CMARKFIND_DIR", "")
	t.Setenv("CMARKFIND_INDEX", "")
	t.Setenv("XDG_DATA_HOME", filepath.Join(d, "xdg"))
	return d
}

func TestLocateFollowsTheOrderAndSaysWhy(t *testing.T) {
	cwd := inCwd(t)
	local := filepath.Join(cwd, ".cmarkfind")
	if err := os.Mkdir(local, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CMARKFIND_DIR", "/env/dir")
	t.Setenv("CMARKFIND_DB", "/env/db/corpus.db")
	steps := []struct {
		db, dir, path, why string
	}{
		{"/flag/x.db", "/flag/dir", "/flag/x.db", "-db"},
		{"", "/flag/dir", "/flag/dir/corpus.db", "-dir"}, // a flag beats a variable
	}
	for _, s := range steps {
		if p, why := corpus.Locate(s.db, s.dir); p != s.path || why != s.why {
			t.Errorf("Locate(%q, %q) = %q, %q; want %q, %q", s.db, s.dir, p, why, s.path, s.why)
		}
	}
	t.Setenv("CMARKFIND_DB", "")
	if p, why := corpus.Locate("", "/flag/dir"); p != "/flag/dir/corpus.db" || why != "-dir" {
		t.Errorf("-dir: %q, %q", p, why)
	}
	if p, why := corpus.Locate("", ""); p != "/env/dir/corpus.db" || why != "CMARKFIND_DIR" {
		t.Errorf("CMARKFIND_DIR: %q, %q", p, why)
	}
	t.Setenv("CMARKFIND_DIR", "")
	if p, why := corpus.Locate("", ""); p != filepath.Join(local, "corpus.db") || why != "./.cmarkfind" {
		t.Errorf("working directory: %q, %q", p, why)
	}
	os.Remove(local)
	if p, why := corpus.Locate("", ""); p != filepath.Join(cwd, "xdg", "cmarkfind", "corpus.db") || why != "default" {
		t.Errorf("default: %q, %q", p, why)
	}
}

func TestALocalDirectoryIsOnlyTheOneInTheWorkingDirectoryAndOnlyWhenItIsADirectory(t *testing.T) {
	cwd := inCwd(t)
	def := filepath.Join(cwd, "xdg", "cmarkfind", "corpus.db")
	os.WriteFile(filepath.Join(cwd, ".cmarkfind"), []byte("a file"), 0o644) // a file is not a directory
	if p, why := corpus.Locate("", ""); p != def || why != "default" {
		t.Errorf("a file named .cmarkfind: %q, %q", p, why)
	}
	os.Remove(filepath.Join(cwd, ".cmarkfind"))
	os.MkdirAll(filepath.Join(cwd, "up", ".cmarkfind"), 0o755) // a parent's is not looked for from below
	os.MkdirAll(filepath.Join(cwd, ".cmarkfind-not", "sub"), 0o755)
	os.Mkdir(filepath.Join(cwd, "sub"), 0o755)
	os.Chdir(filepath.Join(cwd, "sub"))
	os.Mkdir(filepath.Join(cwd, ".cmarkfind"), 0o755)
	if p, why := corpus.Locate("", ""); p != def || why != "default" {
		t.Errorf("a .cmarkfind in the parent of the working directory: %q, %q", p, why)
	}
}

func TestLocateNeverCreatesAnything(t *testing.T) {
	cwd := inCwd(t)
	corpus.Locate("", filepath.Join(cwd, "new"))
	if _, err := os.Stat(filepath.Join(cwd, "new")); err == nil {
		t.Error("Locate made a directory")
	}
}

func TestPathFromEnvAnswersAsLocateWithNoFlags(t *testing.T) {
	cwd := inCwd(t)
	os.Mkdir(filepath.Join(cwd, ".cmarkfind"), 0o755)
	want, _ := corpus.Locate("", "")
	if got := corpus.PathFromEnv(); got != want {
		t.Errorf("PathFromEnv %q, Locate %q", got, want)
	}
}

func TestTheIndexesLiveBesideTheIndexFileInThatDirectory(t *testing.T) {
	cwd := inCwd(t)
	p, _ := corpus.Locate("", filepath.Join(cwd, "ws"))
	if got := corpus.DefaultIndexDir(p); got != filepath.Join(cwd, "ws", "index") {
		t.Errorf("index folder %q", got)
	}
}

func TestAnIndexFileFromTheVariableBeatsADirectoryFromTheVariable(t *testing.T) {
	inCwd(t)
	t.Setenv("CMARKFIND_DB", "/env/db/corpus.db")
	t.Setenv("CMARKFIND_DIR", "/env/dir")
	if p, why := corpus.Locate("", ""); p != "/env/db/corpus.db" || why != "CMARKFIND_DB" {
		t.Errorf("%q, %q", p, why)
	}
}
