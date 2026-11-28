package remote_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rsdoiel/cmarkfind/index"
	"github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
)

// cmarkfind DR-0020 items 5 and 6: OpenIndex is the one way a client opens a
// published index, and Found says how much the manifest lists.

func TestOpenIndexOpensWhatTheServerPublishesAndAsksForNoShard(t *testing.T) {
	s := serve(t, buildIndex(t, 3))
	ix, err := remote.OpenIndex(context.Background(), fetcher(), s.manifest())
	if err != nil {
		t.Fatal(err)
	}
	if ix.Generation() != 3 || ix.Count() != 3 {
		t.Errorf("generation %d, pages %d", ix.Generation(), ix.Count())
	}
	for _, r := range s.requests() {
		if !strings.HasSuffix(r, "manifest.json") {
			t.Errorf("opening asked for more than the manifest: %s", r)
		}
	}
	if hits := search(t, ix, "tomatoes"); len(hits) != 2 {
		t.Errorf("%d hits for tomatoes, want 2", len(hits))
	}
}

func TestOpenIndexAgreesWithDiscover(t *testing.T) {
	s := serve(t, buildIndex(t, 5))
	ix, err := remote.OpenIndex(context.Background(), fetcher(), s.manifest())
	if err != nil {
		t.Fatal(err)
	}
	f, err := remote.Discover(context.Background(), fetcher(), s.manifest())
	if err != nil {
		t.Fatal(err)
	}
	if f.Generation != ix.Generation() || f.Pages != ix.Count() {
		t.Errorf("Discover says generation %d, %d pages; OpenIndex gives %d, %d", f.Generation, f.Pages, ix.Generation(), ix.Count())
	}
}

func TestOpenIndexRefusesWhatDiscoverRefuses(t *testing.T) {
	ctx := context.Background()
	// nothing there
	if _, err := remote.OpenIndex(ctx, fetcher(), serve(t, t.TempDir()).manifest()); !index.IsMissing(err) {
		t.Errorf("a missing manifest: %v", err)
	}
	// a server that is gone
	dead := serve(t, buildIndex(t, 1))
	m := dead.manifest()
	dead.Close()
	if _, err := remote.OpenIndex(ctx, fetcher(), m); err == nil || index.IsDataError(err) {
		t.Errorf("an unreachable server should be unavailable, got %v", err)
	}
	// a feature this reader lacks
	dir := buildIndex(t, 1)
	rewriteManifest(t, dir, func(m map[string]any) { m["required"] = []any{"future-feature/9"} })
	if _, err := remote.OpenIndex(ctx, fetcher(), serve(t, dir).manifest()); !index.IsDataError(err) {
		t.Errorf("an unknown required feature: %v", err)
	}
	// a redirect to another origin is refused and the other origin is never asked
	other := serve(t, buildIndex(t, 1))
	hostile := serve(t, buildIndex(t, 1))
	hostile.over = func(w http.ResponseWriter, r *http.Request, rel string) bool {
		if rel == "manifest.json" {
			http.Redirect(w, r, other.URL+"/cmarkfind/manifest.json", http.StatusFound)
			return true
		}
		return false
	}
	if _, err := remote.OpenIndex(ctx, fetcher(), hostile.manifest()); err == nil {
		t.Error("followed a redirect to another origin")
	}
	if n := len(other.requests()); n != 0 {
		t.Errorf("the other origin was asked %d times", n)
	}
	// a shard that is not what the manifest says is a data error when it is read, not a panic
	bad := serve(t, buildIndex(t, 1))
	shard := firstShard(t, bad.dirOf())
	bad.over = func(w http.ResponseWriter, r *http.Request, rel string) bool {
		if rel == shard {
			w.Write([]byte("not what the manifest says"))
			return true
		}
		return false
	}
	ix, err := remote.OpenIndex(ctx, fetcher(), bad.manifest())
	if err != nil {
		return // refused at open: also fine
	}
	n, _ := index.ParseQuery("tomatoes", nil)
	if _, err := ix.Search(n, 10); err != nil && !index.IsDataError(err) {
		t.Errorf("a lying shard: %v (want a data error)", err)
	}
}

// listedInManifest adds up every [digest, size] pair the manifest names.
func listedInManifest(t *testing.T, dir string) (files int, bytes int64) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case []any:
			if len(x) == 2 {
				if d, ok := x[0].(string); ok && len(d) == 64 {
					if n, ok := x[1].(float64); ok && !seen[d] {
						seen[d] = true
						files++
						bytes += int64(n)
						return
					}
				}
			}
			for _, e := range x {
				walk(e)
			}
		case map[string]any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(m)
	return files, bytes
}

// The manifest names the chunk, document-range and filter files with their
// sizes; the page-text files (one per page) are named inside the document files,
// with no size. So Files is the manifest's files plus a file for each page, and
// Bytes is what the manifest lists, at least what a download will fetch.
func TestFoundSaysHowManyFilesTheIndexHasAndAtLeastHowManyBytesAndHowBigTheManifestIs(t *testing.T) {
	dir := buildIndex(t, 2)
	s := serve(t, dir)
	f, err := remote.Discover(context.Background(), fetcher(), s.manifest())
	if err != nil {
		t.Fatal(err)
	}
	onDisk := 0
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() != "manifest.json" {
			onDisk++
		}
		return nil
	})
	listed, listedBytes := listedInManifest(t, dir)
	mf, err := os.Stat(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Files != onDisk {
		t.Errorf("Files %d, but the index has %d files besides the manifest (the manifest names %d, and there is a page-text file for each of %d pages)", f.Files, onDisk, listed, f.Pages)
	}
	if f.Bytes != listedBytes || f.Bytes == 0 {
		t.Errorf("Bytes %d, the manifest lists %d", f.Bytes, listedBytes)
	}
	if f.ManifestBytes != mf.Size() {
		t.Errorf("ManifestBytes %d, the file is %d", f.ManifestBytes, mf.Size())
	}
	// nothing but the manifest was fetched to learn it
	for _, r := range s.requests() {
		if !strings.HasSuffix(r, "manifest.json") {
			t.Errorf("Discover fetched %s", r)
		}
	}
}

var _ = fetch.Options{}
