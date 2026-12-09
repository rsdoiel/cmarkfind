package cli

import (
	"strings"
	"testing"
)

// DR-0022: a build reads the whole set; -batch, -every and -until-done are gone.
func TestBatchEveryAndUntilDoneAreUnknownOptions(t *testing.T) {
	srv, db := webSite(t), dbPath(t)
	for _, extra := range [][]string{{"-batch", "1"}, {"-every", "1s"}, {"-until-done"}} {
		args := append([]string{onFile, db, "indexer", "build"}, extra...)
		args = append(args, srv.URL)
		if r := do(t, args...); r.code != 2 {
			t.Errorf("%v: exit %d, want 2: %+v", extra, r.code, r)
		}
	}
}

func TestABuildReportsNoRemainingAndNothingIsPending(t *testing.T) {
	srv, db := webSite(t), dbPath(t)
	r := do(t, onFile, db, "indexer", "build", srv.URL)
	if r.code != 0 || strings.Contains(r.out, "remaining") {
		t.Fatalf("%+v", r)
	}
	j := parseJSON(t, do(t, onFile, db, "indexer", "build", "-json", srv.URL).out)
	if _, ok := j["remaining"]; ok {
		t.Errorf("json has remaining: %v", j)
	}
	if st := do(t, onFile, db, "list"); strings.Contains(st.out, "pending") {
		t.Errorf("stats: %q", st.out)
	}
	if j := parseJSON(t, do(t, onFile, db, "list", "-json").out); j["pending"] != nil {
		t.Errorf("stats json: %v", j)
	}
	if j := parseJSON(t, do(t, onFile, db, "search", "-json", "badgers").out); j["pending"] != nil {
		t.Errorf("search json: %v", j)
	}
}
