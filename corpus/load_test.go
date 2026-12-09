package corpus_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/rsdoiel/cmarkfind/corpus"
)

// The index file and the indexes are where cmarkfind.yaml says, and nothing
// else names them.

func inCwd(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	t.Chdir(d)
	t.Setenv("CMARKFIND_DIR", "")
	t.Setenv("XDG_DATA_HOME", filepath.Join(d, "xdg"))
	t.Setenv("HOME", filepath.Join(d, "home"))
	t.Setenv("LocalAppData", filepath.Join(d, "appdata"))
	return d
}

func writeYAML(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, corpus.ConfigName), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadConfigWithNoFileInTheDefaultDirectoryIsTheDefaults(t *testing.T) {
	inCwd(t)
	c, err := corpus.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if c.IndexFile != corpus.DefaultPath() || c.IndexDir != filepath.Join(filepath.Dir(corpus.DefaultPath()), "index") || c.From != "default" || c.Found {
		t.Errorf("%+v", c)
	}
	if _, err := os.Stat(filepath.Dir(c.File)); err == nil {
		t.Error("LoadConfig made the directory")
	}
}

func TestLoadConfigOfANamedOrLocalDirectoryWithNoFileIsNoInput(t *testing.T) {
	cwd := inCwd(t)
	t.Setenv("CMARKFIND_DIR", filepath.Join(cwd, "typo"))
	_, err := corpus.LoadConfig()
	if !errors.Is(err, corpus.ErrNoConfig) || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("CMARKFIND_DIR with no file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cwd, "typo")); err == nil {
		t.Error("LoadConfig made the directory")
	}
	t.Setenv("CMARKFIND_DIR", "")
	os.Mkdir(filepath.Join(cwd, ".cmarkfind"), 0o755)
	if _, err := corpus.LoadConfig(); !errors.Is(err, corpus.ErrNoConfig) {
		t.Errorf("./.cmarkfind with no file: %v", err)
	}
}

func TestLoadConfigReadsTheFileAndSaysWhichDirectory(t *testing.T) {
	cwd := inCwd(t)
	writeYAML(t, filepath.Join(cwd, ".cmarkfind"), "index_file: mine.db\nindex_dir: /elsewhere/ix\n")
	c, err := corpus.LoadConfig()
	if err != nil || c.IndexFile != filepath.Join(cwd, ".cmarkfind", "mine.db") || c.IndexDir != "/elsewhere/ix" || c.From != "./.cmarkfind" {
		t.Errorf("%+v %v", c, err)
	}
	writeYAML(t, filepath.Join(cwd, "env"), "index_file: e.db\n")
	t.Setenv("CMARKFIND_DIR", "env")
	c, err = corpus.LoadConfig()
	if err != nil || c.IndexFile != filepath.Join(cwd, "env", "e.db") || c.From != "CMARKFIND_DIR" {
		t.Errorf("%+v %v", c, err)
	}
	writeYAML(t, filepath.Join(cwd, "env"), "nonsense: 1\n")
	if _, err := corpus.LoadConfig(); !errors.Is(err, corpus.ErrConfig) {
		t.Errorf("bad file: %v", err)
	}
}

func TestTheRemovedVariablesAreNotRead(t *testing.T) {
	cwd := inCwd(t)
	t.Setenv("CMARKFIND_DB", filepath.Join(cwd, "env.db"))
	t.Setenv("CMARKFIND_INDEX", filepath.Join(cwd, "envix"))
	c, err := corpus.LoadConfig()
	if err != nil || c.IndexFile != corpus.DefaultPath() || c.IndexDir != corpus.DefaultIndexDir(c.IndexFile) {
		t.Errorf("%+v %v", c, err)
	}
}

func TestOpenConfigUsesTheFilesIndexDirectory(t *testing.T) {
	cwd := inCwd(t)
	file, dir := filepath.Join(cwd, "a.db"), filepath.Join(cwd, "far", "ix")
	db, err := corpus.OpenConfig(corpus.Config{IndexFile: file, IndexDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if db.IndexDir() != dir {
		t.Errorf("index folder %q", db.IndexDir())
	}
	plain, err := corpus.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	if got := plain.IndexDir(); got != filepath.Join(cwd, "index") {
		t.Errorf("Open: index folder %q, want the one beside the file", got)
	}
}
