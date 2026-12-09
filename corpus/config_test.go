package corpus_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rsdoiel/cmarkfind/corpus"
)

// cmarkfind.yaml says where the index file and the indexes are, and carries the
// server's settings, which package server checks.

func writeConfig(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "cmarkfind.yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConfigDirTakesTheVariableThenTheLocalDirectoryThenTheDataDirectory(t *testing.T) {
	cwd := inCwd(t)
	local := filepath.Join(cwd, ".cmarkfind")
	os.Mkdir(local, 0o755)
	t.Setenv("CMARKFIND_DIR", "ws") // relative: made absolute
	if d, why := corpus.ConfigDir(); d != filepath.Join(cwd, "ws") || why != "CMARKFIND_DIR" {
		t.Errorf("variable: %q, %q", d, why)
	}
	t.Setenv("CMARKFIND_DIR", "")
	if d, why := corpus.ConfigDir(); d != local || why != "./.cmarkfind" {
		t.Errorf("local: %q, %q", d, why)
	}
	os.Remove(local)
	os.WriteFile(local, []byte("a file"), 0o644)
	if d, why := corpus.ConfigDir(); d != filepath.Join(cwd, "xdg", "cmarkfind") || why != "default" {
		t.Errorf("default: %q, %q", d, why)
	}
}

func TestAMissingFileGivesTheDefaultsAndSaysItWasNotFound(t *testing.T) {
	d := t.TempDir()
	c, err := corpus.ReadConfig(d)
	if err != nil {
		t.Fatal(err)
	}
	want := corpus.Config{File: filepath.Join(d, "cmarkfind.yaml"), IndexFile: filepath.Join(d, "index.db"), IndexDir: filepath.Join(d, "index"), Server: map[string]string{}}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("got %#v want %#v", c, want)
	}
}

func TestPathsAreRelativeToTheFilesDirectoryAndOtherwiseLiteral(t *testing.T) {
	d := t.TempDir()
	writeConfig(t, d, "index_file: db/x.db\nindex_dir: /srv/index\n")
	c, err := corpus.ReadConfig(d)
	if err != nil || !c.Found || c.IndexFile != filepath.Join(d, "db", "x.db") || c.IndexDir != "/srv/index" {
		t.Fatalf("%#v %v", c, err)
	}
	writeConfig(t, d, "index_file: ~/x.db\nindex_dir: $HOME\n")
	c, err = corpus.ReadConfig(d)
	if err != nil || c.IndexFile != filepath.Join(d, "~", "x.db") || c.IndexDir != filepath.Join(d, "$HOME") {
		t.Errorf("nothing is expanded: %#v %v", c, err)
	}
}

// A key left out has the default; the index folder does not follow index_file.
func TestAKeyLeftOutHasTheBuiltInDefault(t *testing.T) {
	d := t.TempDir()
	for _, text := range []string{"", "# only a comment\n", "index_file: /elsewhere/c.db\n", "server:\n"} {
		writeConfig(t, d, text)
		c, err := corpus.ReadConfig(d)
		if err != nil || c.IndexDir != filepath.Join(d, "index") || len(c.Server) != 0 || !c.Found {
			t.Errorf("%q: %#v %v", text, c, err)
		}
	}
}

func TestTheServerSectionIsReturnedAsText(t *testing.T) {
	d := t.TempDir()
	writeConfig(t, d, "server:\n  port: 8900\n  hosts: [harvey.local, 'harvey.lan:80']\n  info: on\n  title: \"My search\"\n")
	c, err := corpus.ReadConfig(d)
	want := map[string]string{"port": "8900", "hosts": "harvey.local,harvey.lan:80", "info": "on", "title": "My search"}
	if err != nil || !reflect.DeepEqual(c.Server, want) {
		t.Errorf("%#v %v", c.Server, err)
	}
}

func TestAFileThatCannotBeUsedIsAConfigErrorNamingFileAndKey(t *testing.T) {
	for _, tc := range []struct{ text, names string }{
		{"index_file: [\n", ""},
		{"- a\n- b\n", ""},
		{"corpus_bd: x\n", "corpus_bd"},
		{"index_file:\n", "index_file"},
		{"index_file: ''\n", "index_file"},
		{"index_dir: [a]\n", "index_dir"},
		{"index_file: a\nindex_file: b\n", "index_file"},
		{"server: 8900\n", "server"},
		{"server:\n  port:\n", "server.port"},
		{"server:\n  port: {a: 1}\n", "server.port"},
		{"server:\n  port: 1\n  port: 2\n", "server.port"},
		{"server:\n  hosts: [[a]]\n", "server.hosts"},
		{"server:\n  hosts: ['a,b']\n", "server.hosts"},
		{"server:\n  port: [1]\n", "server.port"},
		{"index_file: &p x\nindex_dir: *p\n", "index_dir"},
		{"index_file: a\n---\nindex_file: b\n", ""},
		{"# " + strings.Repeat("x", 70000) + "\n", ""},
	} {
		d := t.TempDir()
		writeConfig(t, d, tc.text)
		_, err := corpus.ReadConfig(d)
		if !errors.Is(err, corpus.ErrConfig) || !strings.Contains(err.Error(), "cmarkfind.yaml") || !strings.Contains(err.Error(), tc.names) {
			t.Errorf("%.40q: %v", tc.text, err)
		}
	}
}

func TestAFileThatIsADirectoryIsAnError(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "cmarkfind.yaml"), 0o755)
	if _, err := corpus.ReadConfig(d); err == nil {
		t.Error("no error")
	}
}
