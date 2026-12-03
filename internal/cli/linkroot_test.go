package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A folder reached through a symbolic link is built like any other; on macOS
// every temporary folder is one.

func linkTo(t *testing.T, dir string) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip("no symlinks here")
	}
	return link
}

func TestALocalSiteReachedThroughALinkIsBuiltAndNamedByThePathGiven(t *testing.T) {
	t.Setenv("CMARKFIND_INDEX", "")
	root := linkTo(t, writeTree(t, map[string]string{
		".well-known/toc.opml": `<opml version="2.0"><head/><body><outline text="a" url="/a.md"/></body></opml>`,
		"a.md":                 "# Wombat\n",
	}))
	db := dbPath(t)
	r := do(t, "-db", db, "indexer", "build", root)
	if r.code != 0 || !strings.Contains(r.out, "added 1") {
		t.Fatalf("%+v", r)
	}
	if got := sourceOf(t, db, root); got == "" {
		t.Errorf("no set named %s: %+v", root, do(t, "-db", db, "list"))
	}
}

func TestACollectionFolderThatIsALinkIsRead(t *testing.T) {
	t.Setenv("CMARKFIND_INDEX", "")
	root := linkTo(t, writeTree(t, writingFiles))
	db := dbPath(t)
	r := do(t, "-db", db, "indexer", "build", "-name", "w", root)
	if r.code != 0 || !strings.Contains(r.out, "added 5") || strings.Contains(r.errOut, "not followed") {
		t.Fatalf("%+v", r)
	}
	if got := setHits(t, db, "search", "numbats"); len(got) != 1 || got[0] != "collection://w/essays/deep/c.md" {
		t.Errorf("%v", got)
	}
	if again := do(t, "-db", db, "indexer", "build", "-name", "w", root); !strings.Contains(again.out, "unchanged 5") {
		t.Errorf("%+v", again)
	}
}
