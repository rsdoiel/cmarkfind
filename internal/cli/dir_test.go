package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rsdoiel/cmarkfind/corpus"
)

// Every verb takes the index file and the index folder from cmarkfind.yaml:
// -db, -dir, CMARKFIND_DB and CMARKFIND_INDEX are gone.

// onFile before a file in a test's arguments to do: run with a configuration
// that names it as the index file, with the indexes beside it.
const onFile = "@index_file"

// useIndex points CMARKFIND_DIR at a new configuration naming file and dir.
func useIndex(t *testing.T, file, dir string) {
	t.Helper()
	cfg := t.TempDir()
	text := fmt.Sprintf("index_file: %q\nindex_dir: %q\n", file, dir)
	if len(serverKeys) > 0 {
		text += "server:\n  " + strings.Join(serverKeys, "\n  ") + "\n"
	}
	if err := os.WriteFile(filepath.Join(cfg, "cmarkfind.yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CMARKFIND_DIR", cfg)
}

// indexDir, when a test sets it with indexDirIs, is the index_dir of every
// configuration onFile makes.
var indexDir string

func indexDirIs(t *testing.T, dir string) {
	t.Helper()
	old := indexDir
	indexDir = dir
	t.Cleanup(func() { indexDir = old })
}

// serverKeys, when a test sets it with serverIs, is the server section of every
// configuration onFile makes, a key to a line.
var serverKeys []string

func serverIs(t *testing.T, keys ...string) {
	t.Helper()
	old := serverKeys
	serverKeys = keys
	t.Cleanup(func() { serverKeys = old })
}

// configured applies a leading onFile and returns the arguments after it.
func configured(t *testing.T, args []string) []string {
	t.Helper()
	if len(args) < 2 || args[0] != onFile {
		return args
	}
	file, err := filepath.Abs(args[1])
	if err != nil {
		t.Fatal(err)
	}
	dir := indexDir
	if dir == "" {
		dir = filepath.Join(filepath.Dir(file), "index")
	}
	useIndex(t, file, dir)
	return args[2:]
}

// TestMain keeps the tests away from the person's own configuration and index:
// CMARKFIND_DIR names an empty folder, so a test that configures nothing is exit
// 66. A test of the default folder clears it, with inWorkspace.
func TestMain(m *testing.M) {
	d, err := os.MkdirTemp("", "cmarkfind-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv("CMARKFIND_DIR", d)
	code := m.Run()
	os.RemoveAll(d)
	os.Exit(code)
}

func inWorkspace(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	t.Chdir(d)
	t.Setenv("CMARKFIND_DIR", "")
	t.Setenv("XDG_DATA_HOME", filepath.Join(d, "xdg"))
	t.Setenv("HOME", filepath.Join(d, "home"))
	t.Setenv("LocalAppData", filepath.Join(d, "appdata"))
	return d
}

// defaultDir is the default configuration directory, which each system puts in
// its own place; call it after inWorkspace.
func defaultDir() string { return filepath.Dir(corpus.DefaultPath()) }

func writeYAML(t *testing.T, dir, text string) {
	t.Helper()
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "cmarkfind.yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTheVerbsPutTheIndexFileAndTheIndexesWhereTheFileSays(t *testing.T) {
	ws := inWorkspace(t)
	cfg := filepath.Join(ws, ".cmarkfind")
	writeYAML(t, cfg, "index_file: ../data/mine.db\nindex_dir: ../far/ix\n")
	if r := do(t, "indexer", "build", localSite(t)); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, p := range []string{"data/mine.db", "far/ix/sets"} {
		if _, err := os.Stat(filepath.Join(ws, p)); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	if _, err := os.Stat(defaultDir()); err == nil {
		t.Error("the default directory was made")
	}
	for _, p := range []string{"data/index", ".cmarkfind/index.db"} {
		if _, err := os.Stat(filepath.Join(ws, p)); err == nil {
			t.Errorf("%s was made", p)
		}
	}
	for _, args := range [][]string{{"search", "otter"}, {"indexer", "validate"}, {"list"}, {"server", "show"}} {
		if r := do(t, args...); r.code != 0 {
			t.Errorf("%v: %+v", args, r)
		}
	}
	want := "index file " + filepath.Join(ws, "data", "mine.db") + " (from ./.cmarkfind)"
	if r := do(t, "server", "show"); !strings.Contains(r.out, want) {
		t.Errorf("show lacks %q:\n%s", want, r.out)
	}
}

func TestANamedDirectoryWithNoFileIsExit66AndNothingIsMade(t *testing.T) {
	ws := inWorkspace(t)
	t.Setenv("CMARKFIND_DIR", filepath.Join(ws, "typo"))
	for _, args := range [][]string{{"search", "otter"}, {"list"}, {"indexer", "build", localSite(t)}, {"server", "show"}, {"server"}} {
		r := do(t, args...)
		if r.code != 66 || !strings.Contains(r.errOut, "cmarkfind init") || !strings.Contains(r.errOut, "typo") {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if _, err := os.Stat(filepath.Join(ws, "typo")); err == nil {
		t.Error("the directory was made")
	}
	if r := do(t, "init"); r.code != 0 {
		t.Fatalf("init: %+v", r)
	}
	if r := do(t, "indexer", "build", localSite(t)); r.code != 0 {
		t.Errorf("build after init: %+v", r)
	}
}

func TestABadFileIsExit78ForTheVerbsThatReadIt(t *testing.T) {
	ws := inWorkspace(t)
	t.Setenv("CMARKFIND_DIR", ws)
	for _, c := range []struct{ text, names string }{
		{"nonsense: 1\n", "nonsense"},
		{"server:\n  port: 99999\n", "port"},
		{"server:\n  colour: red\n", "colour"},
	} {
		writeYAML(t, ws, c.text)
		for _, args := range [][]string{{"list"}, {"search", "otter"}, {"indexer", "build", localSite(t)}} {
			r := do(t, args...)
			if r.code != 78 || !strings.Contains(r.errOut, c.names) || !strings.Contains(r.errOut, "cmarkfind.yaml") {
				t.Errorf("%q %v: %+v", c.text, args, r)
			}
		}
		// what needs no index still works, and init leaves the file
		for _, args := range [][]string{{"help"}, {"completion", "bash"}, {"init"}} {
			if r := do(t, args...); r.code != 0 {
				t.Errorf("%q %v: %+v", c.text, args, r)
			}
		}
	}
	j := parseJSON(t, do(t, "list", "-json").out)
	if j["class"] != "config" {
		t.Errorf("%v", j)
	}
}

func TestTheRemovedOptionsAreUnknown(t *testing.T) {
	ws := inWorkspace(t)
	for _, args := range [][]string{{"-db", "x.db", "list"}, {"-db=x.db", "list"}, {"-dir", ws, "list"}, {"-dir=" + ws, "list"}} {
		if r := do(t, args...); r.code != 2 || !strings.Contains(r.errOut, "unknown option") {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

func TestTheRemovedVariablesDoNothing(t *testing.T) {
	ws := inWorkspace(t)
	t.Setenv("CMARKFIND_DB", filepath.Join(ws, "env.db"))
	t.Setenv("CMARKFIND_INDEX", filepath.Join(ws, "envix"))
	if r := do(t, "indexer", "build", localSite(t)); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	def := defaultDir()
	for _, p := range []string{"index.db", "index", "cmarkfind.yaml"} {
		if _, err := os.Stat(filepath.Join(def, p)); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	for _, p := range []string{"env.db", "envix"} {
		if _, err := os.Stat(filepath.Join(ws, p)); err == nil {
			t.Errorf("%s was made", p)
		}
	}
}
