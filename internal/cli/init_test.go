package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cmarkfind init writes a starting cmarkfind.yaml and never overwrites one.

func TestInitWritesTheFileWhereTheConfigurationIsLookedFor(t *testing.T) {
	ws := inWorkspace(t)
	check := func(dir string) {
		t.Helper()
		p := filepath.Join(dir, "cmarkfind.yaml")
		r := do(t, "init")
		if r.code != 0 || !strings.Contains(r.out, "wrote "+p) {
			t.Fatalf("%+v", r)
		}
		data, err := os.ReadFile(p)
		if err != nil || !strings.Contains(string(data), "\ncorpus_db: corpus.db ") {
			t.Fatalf("%s %v", data, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "corpus.db")); err == nil {
			t.Error("init made an index file")
		}
	}
	check(filepath.Join(ws, "xdg", "cmarkfind")) // the default
	os.Mkdir(filepath.Join(ws, ".cmarkfind"), 0o755)
	check(filepath.Join(ws, ".cmarkfind"))
	t.Setenv("CMARKFIND_DIR", filepath.Join(ws, "new", "deeper")) // made
	check(filepath.Join(ws, "new", "deeper"))
}

func TestInitLeavesAFileThatIsThere(t *testing.T) {
	ws := inWorkspace(t)
	t.Setenv("CMARKFIND_DIR", ws)
	p := filepath.Join(ws, "cmarkfind.yaml")
	os.WriteFile(p, []byte("mine\n"), 0o600)
	r := do(t, "init")
	if r.code != 0 || !strings.Contains(r.out, p) || !strings.Contains(r.out, "left as it is") {
		t.Errorf("%+v", r)
	}
	if data, _ := os.ReadFile(p); string(data) != "mine\n" {
		t.Errorf("overwritten: %q", data)
	}
}

func TestInitJSON(t *testing.T) {
	ws := inWorkspace(t)
	t.Setenv("CMARKFIND_DIR", ws)
	for _, want := range []bool{true, false} {
		r := do(t, "init", "-json")
		var got struct {
			File    string `json:"file"`
			Written bool   `json:"written"`
		}
		if err := json.Unmarshal([]byte(r.out), &got); err != nil || r.code != 0 || got.Written != want || got.File != filepath.Join(ws, "cmarkfind.yaml") {
			t.Errorf("%+v %v", r, err)
		}
	}
}

func TestInitRefusals(t *testing.T) {
	ws := inWorkspace(t)
	for _, args := range [][]string{{"init", "here"}, {"-db", "x.db", "init"}, {"-dir", "x", "init"}, {"init", "-force"}} {
		if r := do(t, args...); r.code != 2 {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if _, err := os.Stat(filepath.Join(ws, "xdg")); err == nil {
		t.Error("a refused init made something")
	}
	t.Setenv("CMARKFIND_DIR", ws)
	os.Mkdir(filepath.Join(ws, "cmarkfind.yaml"), 0o755)
	if r := do(t, "init"); r.code != 73 {
		t.Errorf("a directory in the way: %+v", r)
	}
	file := filepath.Join(ws, "plain")
	os.WriteFile(file, nil, 0o644)
	t.Setenv("CMARKFIND_DIR", filepath.Join(file, "sub"))
	if r := do(t, "init"); r.code != 73 {
		t.Errorf("a file in the path: %+v", r)
	}
}

func TestBuildWritesTheDefaultDirectorysFileOnlyWhenItMakesTheDirectory(t *testing.T) {
	ws := inWorkspace(t)
	def := filepath.Join(ws, "xdg", "cmarkfind")
	site := localSite(t)
	if r := do(t, "indexer", "build", site); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	p := filepath.Join(def, "cmarkfind.yaml")
	if _, err := os.Stat(p); err != nil {
		t.Fatal("no file in the new default directory")
	}
	os.Remove(p) // the directory is there now
	do(t, "indexer", "build", site)
	if _, err := os.Stat(p); err == nil {
		t.Error("written into a directory that was already there")
	}
	other := filepath.Join(ws, "other")
	t.Setenv("CMARKFIND_DIR", other)
	do(t, "indexer", "build", site)
	if _, err := os.Stat(filepath.Join(other, "cmarkfind.yaml")); err == nil {
		t.Error("build wrote a file outside the default directory")
	}
}
