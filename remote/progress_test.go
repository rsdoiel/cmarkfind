package remote_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rsdoiel/cmarkfind/index"
	"github.com/rsdoiel/cmarkfind/remote"
)

// a program that embeds the package follows a download file by file and cancels
// it with the context.

// followed mirrors s into dir and gives every call of Progress.
func followed(t *testing.T, s *server, dir string) []remote.Progress {
	t.Helper()
	c := remote.NewClient(fetcher())
	var got []remote.Progress
	c.Progress = func(p remote.Progress) { got = append(got, p) }
	if _, err := c.Mirror(context.Background(), s.manifest(), dir); err != nil {
		t.Fatal(err)
	}
	return got
}

// checkCalls holds what every download's calls have in common: one for each of
// files, Done counting up, Total 0 until it is exact.
func checkCalls(t *testing.T, got []remote.Progress, manifest string, files []string) {
	t.Helper()
	var had []string
	known, done := false, 0
	for i, p := range got {
		if p.Manifest != manifest {
			t.Errorf("call %d: manifest %q", i, p.Manifest)
		}
		if p.Done != done && p.Done != done+1 {
			t.Errorf("call %d: done %d after %d", i, p.Done, done)
		}
		if p.Done == done+1 {
			had = append(had, filepath.ToSlash(p.Name))
		}
		done = p.Done
		switch {
		case p.Total == len(files):
			known = true
		case p.Total != 0 || known:
			t.Errorf("call %d: total %d, the index has %d files", i, p.Total, len(files))
		case !strings.HasPrefix(p.Name, "d/"):
			t.Errorf("call %d: %s was had before the total was known", i, p.Name)
		}
	}
	slices.Sort(had)
	if !slices.Equal(had, files) {
		t.Errorf("reported %q, the index has %q", had, files)
	}
	if n := len(got); n == 0 || got[n-1].Done != len(files) || got[n-1].Total != len(files) {
		t.Errorf("the last call is not the end: %+v", got)
	}
}

func size(t *testing.T, dir string, names []string) (n int64) {
	t.Helper()
	for _, name := range names {
		st, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		n += st.Size()
	}
	return n
}

func TestAFirstDownloadReportsEveryFileAndAnExactTotal(t *testing.T) {
	pub := buildIndex(t, 1)
	s := serve(t, pub)
	dir := filepath.Join(t.TempDir(), "m")
	got := followed(t, s, dir)
	files := names(t, dir)
	checkCalls(t, got, s.manifest(), files)
	if n := len(got); n > 0 {
		want := size(t, pub, append(files, "manifest.json"))
		if got[n-1].Fetched != len(files) || got[n-1].Bytes != want {
			t.Errorf("fetched %d bytes %d, want %d and %d", got[n-1].Fetched, got[n-1].Bytes, len(files), want)
		}
	}
	if asked := filesAsked(s); !slices.Equal(asked, files) {
		t.Errorf("asked %q, each of %q once", asked, files)
	}
}

func TestFilesAlreadyOnDiskCountAsDoneAndNotAsFetched(t *testing.T) {
	pub := buildIndex(t, 1)
	dir := filepath.Join(t.TempDir(), "m")
	mirrored(t, serve(t, pub), dir)
	files := names(t, dir)
	s := serve(t, pub)
	c := remote.NewClient(fetcher())
	var got []remote.Progress
	c.Run() // a run made before the field is set has none
	c.Progress = func(p remote.Progress) { got = append(got, p) }
	if _, err := c.Run().MirrorAgain(context.Background(), s.manifest(), dir); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, got, s.manifest(), files)
	if n := len(got); n > 0 && (got[n-1].Fetched != 0 || got[n-1].Bytes != size(t, pub, []string{"manifest.json"})) {
		t.Errorf("%+v", got[n-1])
	}
}

func TestAnUnchangedGenerationReportsNothing(t *testing.T) {
	pub := buildIndex(t, 1)
	dir := filepath.Join(t.TempDir(), "m")
	mirrored(t, serve(t, pub), dir)
	if got := followed(t, serve(t, pub), dir); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

// newerIndex is a second generation with a page more.
func newerIndex(t *testing.T) string {
	t.Helper()
	return buildIndex(t, 2, index.Doc{Address: "https://pub.example/z.md", Title: "New", Body: "A new page about zebras."})
}

// cancelWhen mirrors s into dir and cancels at the first call for which when is true.
func cancelWhen(t *testing.T, s *server, dir string, when func(remote.Progress) bool) error {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := remote.NewClient(fetcher())
	c.Progress = func(p remote.Progress) {
		if when(p) {
			cancel()
		}
	}
	_, err := c.Mirror(ctx, s.manifest(), dir)
	return err
}

func TestACancelledDownloadKeepsTheHeldCopyAndTheVerifiedFiles(t *testing.T) {
	old := buildIndex(t, 1)
	newer := newerIndex(t)
	for name, when := range map[string]func(remote.Progress) bool{
		"at the first file": func(p remote.Progress) bool { return true },
		"part way":          func(p remote.Progress) bool { return p.Total > 0 && p.Done == p.Total-1 },
		// every file is in: only the check before the swap can still stop it
		"after the last file": func(p remote.Progress) bool { return p.Total > 0 && p.Done == p.Total },
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "m")
			mirrored(t, serve(t, old), dir)
			before := listing(t, dir)
			first := serve(t, newer)
			err := cancelWhen(t, first, dir, when)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v, want context.Canceled", err)
			}
			if !equal(before, listing(t, dir)) {
				t.Error("a cancelled download changed the held copy")
			}
			again := serve(t, newer)
			mirrored(t, again, dir)
			for _, f := range filesAsked(again) {
				if slices.Contains(filesAsked(first), f) {
					t.Errorf("%s was fetched twice", f)
				}
			}
			sameAsPublished(t, newer, dir)
		})
	}
}

func TestACancelWhileAFileIsBeingReadIsCancelled(t *testing.T) {
	pub := buildIndex(t, 1)
	s := serve(t, pub)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.over = func(w http.ResponseWriter, r *http.Request, rel string) bool {
		if !strings.HasPrefix(rel, "w/") {
			return false
		}
		w.Write([]byte("part"))
		w.(http.Flusher).Flush()
		time.AfterFunc(50*time.Millisecond, cancel)
		<-r.Context().Done()
		return true
	}
	dir := filepath.Join(t.TempDir(), "m")
	_, err := remote.NewClient(fetcher()).Mirror(ctx, s.manifest(), dir)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("a cancelled first download left %s", dir)
	}
}
