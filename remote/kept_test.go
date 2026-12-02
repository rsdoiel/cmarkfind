package remote_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/rsdoiel/cmarkfind/index"
	"github.com/rsdoiel/cmarkfind/remote"
)

// no file is fetched twice without need: verified files of a failed run are
// kept, unchanged files come from the held copy, and each is checked again.

// names is the index files of dir besides the manifest.
func names(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for n := range listing(t, dir) {
		if n = filepath.ToSlash(n); n != "manifest.json" {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// failAt serves dir, answering 500 for one file.
func failAt(t *testing.T, dir, rel string) *server {
	s := serve(t, dir)
	s.over = func(w http.ResponseWriter, r *http.Request, got string) bool {
		if got != rel {
			return false
		}
		w.WriteHeader(500)
		return true
	}
	return s
}

// filesAsked is the index files besides the manifest that s was asked for.
func filesAsked(s *server) []string {
	var out []string
	for _, r := range s.requests() {
		if rel := r[len("/cmarkfind/"):]; rel != "manifest.json" {
			out = append(out, rel)
		}
	}
	slices.Sort(out)
	return out
}

// lastFile is the file a download of dir asks for last.
func lastFile(t *testing.T, dir string) string {
	t.Helper()
	s := serve(t, dir)
	if _, err := remote.Mirror(context.Background(), fetcher(), s.manifest(), filepath.Join(t.TempDir(), "m")); err != nil {
		t.Fatal(err)
	}
	r := s.requests()
	return r[len(r)-1][len("/cmarkfind/"):]
}

func mirrored(t *testing.T, s *server, dir string) *remote.Report {
	t.Helper()
	rep, err := remote.Mirror(context.Background(), fetcher(), s.manifest(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func sameAsPublished(t *testing.T, published, dir string) {
	t.Helper()
	if !equal(listing(t, published), listing(t, dir)) {
		t.Errorf("the mirror holds %q, published %q", names(t, dir), names(t, published))
	}
	if _, err := os.Stat(remote.PartialDir(dir)); !os.IsNotExist(err) {
		t.Errorf("kept files were left beside a whole mirror: %v", err)
	}
}

func TestAFailedDownloadKeepsVerifiedFilesAndTheNextAsksForTheRest(t *testing.T) {
	pub := buildIndex(t, 1)
	last := lastFile(t, pub)
	dir := filepath.Join(t.TempDir(), "m")
	bad := failAt(t, pub, last)
	if _, err := remote.Mirror(context.Background(), fetcher(), bad.manifest(), dir); err == nil {
		t.Fatal("no error")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("a partial download was put in place: %v", err)
	}
	s := serve(t, pub)
	rep := mirrored(t, s, dir)
	if got := filesAsked(s); !slices.Equal(got, []string{last}) {
		t.Errorf("asked %q, only %s was missing", got, last)
	}
	if rep.Files != 2 {
		t.Errorf("%d files fetched, want the manifest and one", rep.Files)
	}
	sameAsPublished(t, pub, dir)
}

func TestADamagedKeptFileIsFetchedAgain(t *testing.T) {
	pub := buildIndex(t, 1)
	last := lastFile(t, pub)
	dir := filepath.Join(t.TempDir(), "m")
	remote.Mirror(context.Background(), fetcher(), failAt(t, pub, last).manifest(), dir)
	kept := names(t, remote.PartialDir(dir))
	if len(kept) < 2 || slices.Contains(kept, last) {
		t.Fatalf("kept %q", kept)
	}
	if err := os.WriteFile(filepath.Join(remote.PartialDir(dir), kept[0]), []byte("damaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := serve(t, pub)
	mirrored(t, s, dir)
	want := []string{kept[0], last}
	slices.Sort(want)
	if got := filesAsked(s); !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
	sameAsPublished(t, pub, dir)
}

func TestAFileWithWrongBytesIsNotKept(t *testing.T) {
	pub := buildIndex(t, 1)
	last := lastFile(t, pub)
	dir := filepath.Join(t.TempDir(), "m")
	s := serve(t, pub)
	s.over = func(w http.ResponseWriter, r *http.Request, rel string) bool {
		if rel != last {
			return false
		}
		w.Write([]byte("lies"))
		return true
	}
	if _, err := remote.Mirror(context.Background(), fetcher(), s.manifest(), dir); !index.IsDataError(err) {
		t.Fatalf("err %v", err)
	}
	if kept := names(t, remote.PartialDir(dir)); slices.Contains(kept, last) {
		t.Errorf("kept a file that did not verify: %q", kept)
	}
}

func TestANewGenerationFetchesOnlyTheFilesTheHeldCopyLacks(t *testing.T) {
	old := buildIndex(t, 1)
	newer := buildIndex(t, 2, index.Doc{Address: "https://pub.example/z.md", Title: "New", Body: "A new page about zebras."})
	dir := filepath.Join(t.TempDir(), "m")
	mirrored(t, serve(t, old), dir)
	var lacking []string
	shared := 0
	for _, n := range names(t, newer) {
		if slices.Contains(names(t, old), n) {
			shared++
		} else {
			lacking = append(lacking, n)
		}
	}
	if shared == 0 {
		t.Fatal("the two generations share no file; the test proves nothing")
	}
	s := serve(t, newer)
	opts, _ := paced()
	c := remote.NewClient(opts)
	planned, before := -1, 0
	c.Plan = func(_ string, files int, _ time.Duration) { planned, before = files, len(s.requests()) }
	if _, err := c.Mirror(context.Background(), s.manifest(), dir); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range s.requests() {
		if r != "/robots.txt" && r != "/cmarkfind/manifest.json" {
			got = append(got, r[len("/cmarkfind/"):])
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, lacking) {
		t.Errorf("asked %q, lacking %q", got, lacking)
	}
	if after := len(s.requests()) - before; planned != after {
		t.Errorf("planned %d files, fetched %d after the plan", planned, after)
	}
	sameAsPublished(t, newer, dir)
}

func TestADamagedHeldFileIsFetchedAgainByAReplace(t *testing.T) {
	pub := buildIndex(t, 1)
	dir := filepath.Join(t.TempDir(), "m")
	mirrored(t, serve(t, pub), dir)
	victim := names(t, dir)[0]
	if err := os.WriteFile(filepath.Join(dir, victim), []byte("damaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := serve(t, pub)
	rep, err := remote.NewClient(fetcher()).MirrorAgain(context.Background(), s.manifest(), dir)
	if err != nil || !rep.Changed {
		t.Fatalf("%+v %v", rep, err)
	}
	if got := filesAsked(s); !slices.Equal(got, []string{victim}) {
		t.Errorf("asked %q, only %s was damaged", got, victim)
	}
	sameAsPublished(t, pub, dir)
}

func TestMirrorAgainTakesALowerGenerationAndAFailureKeepsTheHeldCopy(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "m")
	mirrored(t, serve(t, buildIndex(t, 5)), dir)
	before := listing(t, dir)
	lower := buildIndex(t, 4)
	c := remote.NewClient(fetcher())
	if _, err := c.MirrorAgain(context.Background(), failAt(t, lower, firstShard(t, lower)).manifest(), dir); err == nil {
		t.Fatal("no error")
	}
	if !equal(before, listing(t, dir)) {
		t.Error("a failed replace changed the held copy")
	}
	if _, err := c.MirrorAgain(context.Background(), serve(t, lower).manifest(), dir); err != nil {
		t.Fatal(err)
	}
	sameAsPublished(t, lower, dir)
}

func TestACurrentMirrorKeepsNothingBesideIt(t *testing.T) {
	pub := buildIndex(t, 1)
	dir := filepath.Join(t.TempDir(), "m")
	mirrored(t, serve(t, pub), dir)
	newer := buildIndex(t, 2)
	remote.Mirror(context.Background(), fetcher(), failAt(t, newer, firstShard(t, newer)).manifest(), dir)
	mirrored(t, serve(t, pub), dir) // the publisher went back
	sameAsPublished(t, pub, dir)
}
