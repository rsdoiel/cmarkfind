package cli

import "testing"

// -json is global (cmarkfind PL-0004 slice 4): it is read before the verb with
// -db, and still after it. One call of each family sends it both ways and must
// give the same JSON.
func TestJSONIsGlobalAndStillAcceptedAfterTheVerb(t *testing.T) {
	db := filled(t)
	set := setNames(t, db)[0]
	// each call is the verb path, then its arguments
	for name, c := range map[string][2][]string{
		"list":             {{"list"}, {}},
		"list set":         {{"list"}, {set}},
		"search":           {{"search"}, {"otter"}},
		"search-set":       {{"search-set"}, {set, "otter"}},
		"indexer validate": {{"indexer", "validate"}, {}},
		"indexer fields":   {{"indexer", "fields"}, {set}},
		"completion check": {{"completion", "check"}, {"bash"}},
		"help index":       {{"help"}, {"index"}},
	} {
		args := append(append([]string{}, c[0]...), c[1]...)
		before := do(t, append([]string{onFile, db, "-json"}, args...)...)
		after := do(t, append(append(append([]string{onFile, db}, c[0]...), "-json"), c[1]...)...)
		if before.code != after.code || before.out != after.out {
			t.Errorf("%s: -json before and after the verb differ:\n before %+v\n after  %+v", name, before, after)
		}
		if before.code == 2 {
			t.Errorf("%s: -json before the verb is a usage error: %+v", name, before)
		}
		if len(before.out) == 0 || before.out[0] != '{' {
			t.Errorf("%s: -json before the verb did not write JSON: %q", name, before.out)
		}
	}
}

func TestAFailureIsJSONWhenJSONComesBeforeTheVerb(t *testing.T) {
	r := do(t, "-json", "frobnicate")
	if r.code != 2 {
		t.Fatalf("%+v", r)
	}
	if j := parseJSON(t, r.out); j["class"] == nil {
		t.Errorf("no error object: %q", r.out)
	}
}
