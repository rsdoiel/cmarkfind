package corpus

import (
	"errors"
	"strings"
	"testing"
)

// The messages a person reads (the command line prints them after "cmarkfind:")
// use the words of DR-0021: index set and index file, not corpus, collection,
// fill or forget. The Go package keeps its name.
func TestSentinelMessagesUseTheNewWords(t *testing.T) {
	for _, err := range []error{
		ErrBadCollectionName, ErrCollectionRoot, ErrNoCollection, ErrBadAddress, ErrNoSet, ErrAmbiguousSet,
		ErrAllIgnored, ErrRemoteSet, ErrSetExists, ErrNotPublished, ErrBadFieldMapping, ErrNeedsBuild,
		ErrSchema, ErrLocked, ErrIndex, ErrIndexShared,
	} {
		msg := strings.ToLower(err.Error())
		for _, bad := range []string{"corpus", "collection", "forget", "fill"} {
			if strings.Contains(msg, bad) {
				t.Errorf("%q uses %q", err, bad)
			}
		}
	}
	if !strings.Contains(ErrNoSet.Error(), "index set") || !strings.Contains(ErrIndexShared.Error(), "index file") {
		t.Errorf("%q, %q", ErrNoSet, ErrIndexShared)
	}
	if !errors.Is(ErrNoSet, ErrNoSet) {
		t.Fatal("sanity")
	}
}
