package cli

import (
	"os"
	"strings"
	"testing"
)

// DR-0023 items 1, 2 and 4: stats, indexer list and verbs are gone; list says
// what they said.
func TestStatsVerbsAndIndexerListAreGone(t *testing.T) {
	db := filled(t)
	for name, args := range map[string][]string{
		"stats":        {onFile, db, "stats"},
		"verbs":        {"verbs"},
		"indexer list": {onFile, db, "indexer", "list"},
		"bare indexer": {onFile, db, "indexer"},
	} {
		if r := do(t, args...); r.code != 2 {
			t.Errorf("%s: exit %d, want 2: %+v", name, r.code, r)
		}
	}
	if r := do(t, "help"); r.code != 0 {
		t.Fatalf("help: %+v", r)
	}
	for _, topic := range []string{"stats", "verbs"} {
		if r := do(t, "help", topic); r.code == 0 {
			t.Errorf("help %s still answers", topic)
		}
	}
}

func TestListEndsWithTheFileAndItsJSONHasAFileObject(t *testing.T) {
	db := filled(t)
	r := do(t, onFile, db, "list")
	lines := strings.Split(strings.TrimSpace(r.out), "\n")
	last := lines[len(lines)-1]
	if r.code != 0 || !strings.HasPrefix(last, "file "+db) || !strings.Contains(last, "schema 9") || !strings.Contains(last, " bytes") {
		t.Errorf("list: %+v", r)
	}
	j := parseJSON(t, do(t, onFile, db, "list", "-json").out)
	f, _ := j["file"].(map[string]any)
	if f["path"] != db || f["schema_version"] != float64(9) || f["bytes"] == nil || f["bytes"].(float64) <= 0 {
		t.Errorf("file %v", j["file"])
	}
	sets, _ := j["sets"].([]any)
	if len(sets) != 1 {
		t.Fatalf("sets %v", j["sets"])
	}
	s := sets[0].(map[string]any)
	if s["generation"] != float64(1) || s["pages"] != float64(3) || s["chunks"] == nil || s["built_at"] == nil || s["document_only"] == nil {
		t.Errorf("a set row lacks what indexer list said: %v", s)
	}
}

func TestListOfOneSetSaysWhatIndexerListAndStatsSaid(t *testing.T) {
	db, set, dir := built(t)
	r := do(t, onFile, db, "list", set)
	for _, want := range []string{"generation 1", "chunks ", "built ", "pages 3"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("list SET lacks %q:\n%s", want, r.out)
		}
	}
	j := parseJSON(t, do(t, onFile, db, "list", "-json", set).out)
	if j["generation"] != float64(1) || j["chunks"] == nil || j["built_at"] == nil || j["document_only"] == nil || j["not_indexed"] == nil {
		t.Errorf("json %v", j)
	}
	os.RemoveAll(dir)
	if r := do(t, onFile, db, "list", set); r.code != 0 || !strings.Contains(r.out, "built false") {
		t.Errorf("a set with no index: %+v", r)
	}
}
