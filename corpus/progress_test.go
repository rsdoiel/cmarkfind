package corpus

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/toc"
)

// cmarkfind DR-0032 (#12): a web build says how far it has come.

// followed builds w and returns the calls, one line each, addresses as paths.
func followed(t *testing.T, ctx context.Context, w *webSite, o fetch.Options, at func(BuildProgress)) ([]string, []BuildProgress, error) {
	t.Helper()
	db, _ := open(t)
	var said []string
	var calls []BuildProgress
	db.SetBuildProgress(func(p BuildProgress) {
		calls = append(calls, p)
		s := fmt.Sprintf("%s %s %d %d/%d", p.Phase, strings.TrimPrefix(p.Address, w.srv.URL), p.Status, p.Done, p.Total)
		for _, c := range []struct {
			n    int
			word string
		}{{p.Read, "read"}, {p.Missing, "missing"}, {p.Failed, "failed"}, {p.Forbidden, "forbidden"}, {p.Skipped, "skipped"}} {
			if c.n > 0 {
				s += fmt.Sprintf(" %s=%d", c.word, c.n)
			}
		}
		said = append(said, s)
		if at != nil {
			at(p)
		}
	})
	_, err := db.FillRemote(ctx, fetch.New(o), w.toc(), toc.Limits{})
	return said, calls, err
}

func same(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("said\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestABuildFollowsTheOutlineThenEachPageThenTheWriting(t *testing.T) {
	w := newWebSite(t, map[string]string{
		"/a.md":   "# A\n\notter\n",
		"/b.png":  "not markdown",
		"/c.md":   "# C\n\ncrane\n",
		"/p.md":   "# P\n",
		"/m.opml": `<opml version="2.0"><head/><body></body></opml>`,
	})
	w.ctype["/b.png"] = "image/png"
	w.list("/a.md", "/b.png", "/gone.md", "/m.opml", "/p.md", "/c.md")
	w.robots = "User-agent: *\nDisallow: /p.md\n"
	said, _, err := followed(t, context.Background(), w, fetch.Options{Robots: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	same(t, said, []string{
		"outline /.well-known/toc.opml 200 0/0",
		"outline /m.opml 200 0/0",
		"pages /m.opml 200 0/5",
		"pages /a.md 200 1/5 read=1",
		"pages /b.png 200 2/5 read=1 skipped=1",
		"pages /gone.md 404 3/5 read=1 missing=1 skipped=1",
		// robots.txt keeps it out: dealt with, and no request was made
		"pages /gone.md 404 4/5 read=1 missing=1 forbidden=1 skipped=1",
		"pages /c.md 200 5/5 read=2 missing=1 forbidden=1 skipped=1",
		"indexing /c.md 200 5/5 read=2 missing=1 forbidden=1 skipped=1",
	})
}

// With a page failed nothing is written, so no call says it is being written.
func TestABuildWithAFailedPageSaysNothingOfWriting(t *testing.T) {
	w := newWebSite(t, map[string]string{"/a.md": "# A\n", "/b.md": "status:500"})
	said, _, err := followed(t, context.Background(), w, fetch.Options{}, nil)
	if err == nil {
		t.Fatal("no error")
	}
	if last := said[len(said)-1]; last != "pages /b.md 500 2/2 read=1 failed=1" {
		t.Errorf("%q", said)
	}
}

func TestAStoppedBuildMakesNoCallForTheAnswerThatStopsIt(t *testing.T) {
	w := newWebSite(t, map[string]string{"/a.md": "# A\n", "/b.md": "status:429", "/c.md": "# C\n"})
	said, _, err := followed(t, context.Background(), w, fetch.Options{}, nil)
	if err == nil {
		t.Fatal("no error")
	}
	if last := said[len(said)-1]; last != "pages /a.md 200 1/3 read=1" {
		t.Errorf("%q", said)
	}
	o := newWebSite(t, map[string]string{"/.well-known/toc.opml": "status:503"})
	if said, _, err := followed(t, context.Background(), o, fetch.Options{}, nil); err == nil || len(said) != 0 {
		t.Errorf("stopped at the outline: %v %q", err, said)
	}
}

func TestACancelledBuildMakesNoFurtherCall(t *testing.T) {
	for _, at := range []string{"outline", "pages"} {
		w := newWebSite(t, map[string]string{"/a.md": "# A\n", "/b.md": "# B\n"})
		ctx, cancel := context.WithCancel(context.Background())
		_, calls, err := followed(t, ctx, w, fetch.Options{}, func(p BuildProgress) {
			if p.Phase == at {
				cancel()
			}
		})
		cancel()
		want := map[string]int{"outline": 1, "pages": 2}[at] // the call that cancelled is the last
		if err == nil || len(calls) != want || calls[want-1].Phase != at {
			t.Errorf("%s: %v %+v", at, err, calls)
		}
	}
}
