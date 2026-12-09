package cli

import (
	"strings"
	"testing"
)

// The tests of cmarkfind PL-0001, phase 1: messages say index set where they
// mean one. The verb and flag names they mention stay until phase 2.

func TestAMissingFileSaysNoIndexSets(t *testing.T) {
	r := do(t, onFile, t.TempDir()+"/none.db", "list")
	if r.code == 0 || !strings.Contains(r.errOut, "no index sets at ") {
		t.Errorf("%+v", r)
	}
}

func TestSearchWithEveryIndexSetIgnoredSaysSo(t *testing.T) {
	db := filled(t)
	if r := do(t, onFile, db, "indexer", "ignore", setNames(t, db)[0]); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	r := do(t, onFile, db, "search", "otter")
	if !strings.Contains(r.errOut+r.out, "every index set is ignored") {
		t.Errorf("%+v", r)
	}
}
