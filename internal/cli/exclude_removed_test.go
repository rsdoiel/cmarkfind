package cli

import (
	"strings"
	"testing"
)

// exclude and unexclude are gone (the author's decision with the storage
// phase): they are unknown verbs, not deprecated ones.
func TestExcludeAndUnexcludeAreUnknownVerbs(t *testing.T) {
	for _, verb := range []string{"exclude", "unexclude"} {
		r := do(t, verb, "https://example.org/drafts/")
		if r.code != 2 {
			t.Errorf("%s: exit %d, want 2 (unknown verb); out %q err %q", verb, r.code, r.out, r.errOut)
		}
	}
	r := do(t, "help")
	if strings.Contains(r.out, "exclude") {
		t.Errorf("help still lists exclude: %q", r.out)
	}
}

func TestNoHelpTopicOrReportMentionsExclusions(t *testing.T) {
	for _, topic := range []string{"exclude", "unexclude"} {
		if r := do(t, "help", topic); r.code == 0 {
			t.Errorf("help %s still answers", topic)
		}
	}
	db := filled(t)
	r := do(t, onFile, db, "list")
	if strings.Contains(r.out, "excluded") {
		t.Errorf("list mentions exclusions: %q", r.out)
	}
	r = do(t, onFile, db, "list", "-json")
	if strings.Contains(r.out, "excluded") {
		t.Errorf("list JSON mentions exclusions: %q", r.out)
	}
}
