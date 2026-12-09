package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// The tests of cmarkfind PL-0002 phase 2a: the verbs of DR-0021 item 15. An old
// spelling is not an alias: it is an unknown verb or subverb (exit 2).

func TestTheVerbsAreThoseOfDR0021(t *testing.T) {
	want := "init search search-set list discover indexer server completion help"
	if got := strings.Join(verbNames(), " "); got != want {
		t.Errorf("verbs\n got %s\nwant %s", got, want)
	}
	for name, subs := range map[string]string{
		"indexer": "build delete download reference replace refresh validate ignore unignore fields robots user-agent",
	} {
		v, _ := findVerb(name)
		if got := strings.Join(v.Subverbs, " "); got != subs {
			t.Errorf("%s subverbs\n got %s\nwant %s", name, got, subs)
		}
	}
}

func TestAnOldSpellingIsAnUnknownVerbNotAnAlias(t *testing.T) {
	db := filled(t)
	for _, args := range [][]string{
		{"fill", "x"}, {"forget", "x"}, {"pin", "x"}, {"unpin", "x"}, {"tag", "x", "y"}, {"untag", "x", "y"},
		{"set", "list"}, {"set", "show", "x"}, {"set", "ignore", "x"}, {"set", "unignore", "x"}, {"set", "fields", "x"}, {"indexer", "add", "x"}, {"indexer", "discover", "x"},
		{"search", "-tag", "a", "otter"}, {"search", "-pinned", "otter"},
	} {
		if r := do(t, append([]string{onFile, db}, args...)...); r.code != 2 {
			t.Errorf("%v: %+v, want exit 2", args, r)
		}
	}
}

func TestListShowsTheIndexSetsAndOneOfThem(t *testing.T) {
	db := filled(t)
	name := setNames(t, db)[0]
	r := do(t, onFile, db, "list")
	if r.code != 0 || !strings.Contains(r.out, name) || !strings.Contains(r.out, "3 pages") {
		t.Errorf("list: %+v", r)
	}
	r = do(t, onFile, db, "list", name)
	if r.code != 0 || !strings.Contains(r.out, "name "+name) || !strings.Contains(r.out, "index ") {
		t.Errorf("list NAME: %+v", r)
	}
	if r := do(t, onFile, db, "list", "nowhere.example"); r.code != 66 {
		t.Errorf("list of an unknown index set: %+v", r)
	}
	if r := do(t, onFile, db, "list", "a", "b"); r.code != 2 {
		t.Errorf("list with two names: %+v", r)
	}
}

func TestIndexerBuildReadsASourceAndDeleteRemovesTheIndexSet(t *testing.T) {
	db := dbPath(t)
	if r := do(t, onFile, db, "indexer", "build", localSite(t)); r.code != 0 || !strings.Contains(r.out, "added 3") {
		t.Fatalf("build: %+v", r)
	}
	if r := do(t, onFile, db, "indexer", "build"); r.code != 2 || !strings.Contains(r.errOut, "indexer build takes a SOURCE") {
		t.Errorf("build with no source: %+v", r)
	}
	name := setNames(t, db)[0]
	if r := do(t, onFile, db, "indexer", "delete", name); r.code != 0 || !strings.Contains(r.out, "deleted 3") {
		t.Errorf("delete: %+v", r)
	}
	if len(setNames(t, db)) != 0 {
		t.Error("the index set is still listed")
	}
}

func TestIndexerReplaceABuiltIndexSetFromAWebSiteBuildsItAgain(t *testing.T) {
	srv := webSite(t)
	db := dbPath(t)
	if r := do(t, onFile, db, "indexer", "build", srv.URL); r.code != 0 {
		t.Fatalf("build: %+v", r)
	}
	name := setNames(t, db)[0]
	if r := do(t, onFile, db, "indexer", "replace", name); r.code != 0 {
		t.Fatalf("replace: %+v", r)
	}
	if got := setNames(t, db); len(got) != 1 || got[0] != name {
		t.Errorf("index sets after replace: %v", got)
	}
	if r := do(t, onFile, db, "search", "badgers"); r.code != 0 || !strings.Contains(r.out, "/a.md") {
		t.Errorf("search after replace: %+v", r)
	}
}

func TestIndexerReplaceAFolderBuiltIndexSetSaysItsSourceIsNotKept(t *testing.T) {
	db := filled(t)
	name := setNames(t, db)[0]
	r := do(t, onFile, db, "indexer", "replace", name)
	if r.code != 1 || !strings.Contains(r.errOut, "indexer delete") || !strings.Contains(r.errOut, "indexer build") {
		t.Errorf("%+v", r)
	}
	if len(setNames(t, db)) != 1 {
		t.Error("the index set was removed although it could not be rebuilt")
	}
}

func TestIndexerReplaceUnknownAndMissingArguments(t *testing.T) {
	db := filled(t)
	if r := do(t, onFile, db, "indexer", "replace", "nowhere.example"); r.code != 66 {
		t.Errorf("unknown: %+v", r)
	}
	if r := do(t, onFile, db, "indexer", "replace"); r.code != 2 {
		t.Errorf("no argument: %+v", r)
	}
}

func TestIndexerReplaceADownloadedIndexSetFetchesTheNewGeneration(t *testing.T) {
	s := publish(t, buildPublished(t, 1))
	db := newDB(t)
	if r := do(t, onFile, db, "indexer", "download", s.root()); r.code != 0 {
		t.Fatalf("download: %+v", r)
	}
	s.set(buildPublished(t, 5))
	if r := do(t, onFile, db, "indexer", "replace", s.setName()); r.code != 0 {
		t.Fatalf("replace: %+v", r)
	}
	if src := sourceOf(t, db, s.setName()); src != "mirror" {
		t.Errorf("the kind after replace is %q", src)
	}
	r := do(t, onFile, db, "list", "-json")
	if !strings.Contains(r.out, s.setName()) {
		t.Errorf("list: %s", r.out)
	}
}

func TestIndexerReplaceAReferenceStaysAReference(t *testing.T) {
	s := publish(t, buildPublished(t, 1))
	db := newDB(t)
	if r := do(t, onFile, db, "indexer", "reference", s.root()); r.code != 0 {
		t.Fatalf("reference: %+v", r)
	}
	if r := do(t, onFile, db, "indexer", "replace", s.setName()); r.code != 0 {
		t.Fatalf("replace: %+v", r)
	}
	if src := sourceOf(t, db, s.setName()); src != "reference" {
		t.Errorf("the kind after replace is %q", src)
	}
}

func TestIndexerReplaceOfAnUnreachableSiteKeepsTheIndexSet(t *testing.T) {
	s := publish(t, buildPublished(t, 1))
	db := newDB(t)
	if r := do(t, onFile, db, "indexer", "download", s.root()); r.code != 0 {
		t.Fatalf("download: %+v", r)
	}
	s.set("") // the site stops publishing
	if r := do(t, onFile, db, "indexer", "replace", s.setName()); r.code == 0 {
		t.Errorf("replace of an unreachable site succeeded: %+v", r)
	}
	if src := sourceOf(t, db, s.setName()); src != "mirror" {
		t.Errorf("the index set was lost: kind %q", src)
	}
}

// rebuild builds the index set of every folder-built set (or of the named ones)
// again, as `indexer build FOLDER` does, and answers in the words the old
// internal rebuild used: "built N, unchanged M", N being the sets that got a new
// generation. A corpus keeps no pages to rebuild from.
func rebuild(t *testing.T, db string, args ...string) run {
	t.Helper()
	if _, err := os.Stat(db); err != nil {
		return run{code: 66}
	}
	gens := func() map[string]float64 {
		out := map[string]float64{}
		r := do(t, onFile, db, "list", "-json")
		var v struct{ Sets []map[string]any }
		json.Unmarshal([]byte(r.out), &v)
		for _, x := range v.Sets {
			g, _ := x["generation"].(float64)
			out[x["name"].(string)] = g
		}
		return out
	}
	before := gens()
	names := args
	if len(names) == 0 {
		for n := range before {
			names = append(names, n)
		}
	}
	built, unchanged := 0, 0
	for _, n := range names {
		if r := do(t, onFile, db, "indexer", "build", n); r.code != 0 {
			return r
		}
	}
	after := gens()
	for _, n := range names {
		if after[n] != before[n] {
			built++
		} else {
			unchanged++
		}
	}
	return run{code: 0, out: fmt.Sprintf("built %d, unchanged %d\n", built, unchanged)}
}

func TestListSaysBuiltDownloadedAndReferencedAndJSONKeepsItsKeys(t *testing.T) {
	db := filled(t)
	if r := do(t, onFile, db, "list"); !strings.Contains(r.out, "built, 3 pages") || strings.Contains(r.out, "local") {
		t.Errorf("list: %q", r.out)
	}
	if r := do(t, onFile, db, "list", setNames(t, db)[0]); !strings.Contains(r.out, "source built\n") {
		t.Errorf("list NAME: %q", r.out)
	}
	if r := do(t, onFile, db, "list", "-json"); !strings.Contains(r.out, `"source":"local"`) {
		t.Errorf("list -json: %q", r.out)
	}
	s := publish(t, buildPublished(t, 1))
	d2 := newDB(t)
	do(t, onFile, d2, "indexer", "download", s.root())
	if r := do(t, onFile, d2, "list"); !strings.Contains(r.out, "downloaded,") {
		t.Errorf("list of a download: %q", r.out)
	}
	d3 := newDB(t)
	do(t, onFile, d3, "indexer", "reference", s.root())
	if r := do(t, onFile, d3, "list"); !strings.Contains(r.out, "referenced,") {
		t.Errorf("list of a reference: %q", r.out)
	}
}

func TestDiscoverIsATopLevelVerbThatChangesNothing(t *testing.T) {
	s := publish(t, buildPublished(t, 7))
	db := newDB(t)
	r := do(t, onFile, db, "discover", "-json", s.root())
	if r.code != 0 || parseJSON(t, r.out)["generation"] != float64(7) {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(db); err == nil {
		t.Error("discover made a database")
	}
	if r := do(t, onFile, db, "discover"); r.code != 2 || !strings.Contains(r.errOut, "discover takes one") {
		t.Errorf("no argument: %+v", r)
	}
}

// The set verb is gone with its help topic: indexer ignore, unignore and fields
// replace it.
func TestTheSetTopicIsGone(t *testing.T) {
	if r := do(t, "help", "set"); r.code != 2 {
		t.Errorf("help set: %+v, want exit 2", r)
	}
}
